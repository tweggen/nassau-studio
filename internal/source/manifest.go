// Package source reads a process source: process.toml and the Markdown files it lists. It checks
// everything that does not depend on a binding or on the chosen tags.
package source

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/tomlfile"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// Format is the version of the source format that this package reads.
const Format = 0

// ManifestName is the file that makes a directory a process source.
const ManifestName = "process.toml"

// Process is a process source that has passed all checks.
type Process struct {
	Name    string
	Version string
	Title   string
	Output  string // file name for the claude-md target
	Tags    []string
	Roles   map[string]string
	Params  map[string]Param
	Root    *Node // the joined files

	Profiles map[string]Profile

	// What With adds. The text of the process itself does not change.
	Additions map[string][]*Node // by the id of their section, in the order of the overlays
	Sections  []*Node            // of the overlays, in their order
}

// Param is a value that the process sets and its text uses.
type Param struct {
	Value    string `toml:"value"`
	Tightens string `toml:"tightens"` // "up", "down" or empty

	Overlay string `toml:"-"` // the file of the overlay that has set the value, or empty
}

type manifest struct {
	Format  int               `toml:"format"`
	Name    string            `toml:"name"`
	Version string            `toml:"version"`
	Title   string            `toml:"title"`
	Output  string            `toml:"output"`
	Files   []string          `toml:"files"`
	Tags    []string          `toml:"tags"`
	Roles   map[string]string `toml:"roles"`
	Params  map[string]Param  `toml:"params"`

	Profiles map[string]Profile `toml:"profiles"`
}

var isOutput = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.md$`).MatchString

// Load reads the process source in fsys. dir is how errors name that directory. The error is a
// diag.Problems value.
func Load(fsys fs.FS, dir string, v *vocab.Vocabulary) (*Process, error) {
	var problems diag.List
	file := path.Join(dir, ManifestName)
	data, err := fs.ReadFile(fsys, ManifestName)
	if err != nil {
		problems.Add(diag.Pos{File: file}, "%s", reason(err))
		return nil, problems.Err()
	}
	if err := tomlfile.CheckFormat(file, data, Format); err != nil {
		return nil, err
	}
	var m manifest
	lines, err := tomlfile.Decode(file, data, &m)
	if err != nil {
		return nil, err
	}
	m.check(lines, v, &problems)

	var all []*Line
	for _, name := range m.Files {
		if !isFile(name) {
			continue // reported by check
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			problems.Add(lines.Pos("files"), "%s: %s", name, reason(err))
			continue
		}
		if len(all) > 0 {
			all = append(all, blankLine(all[len(all)-1].Pos))
		}
		all = append(all, scan(path.Join(dir, name), data, &problems)...)
	}
	p := &Process{
		Name: m.Name, Version: m.Version, Title: m.Title, Output: m.Output,
		Tags: m.Tags, Roles: m.Roles, Params: m.Params, Profiles: m.Profiles,
		Root: parse(all, map[string]diag.Pos{}, false, &problems),
	}
	p.check(p.Root, p.ids(), v, &problems)
	if err := problems.Err(); err != nil {
		return nil, err
	}
	return p, nil
}

func reason(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "the file does not exist"
	}
	return err.Error()
}

func isFile(name string) bool {
	return fs.ValidPath(name) && !strings.Contains(name, `\`) && strings.HasSuffix(name, ".md")
}

func checkFiles(files []string, bad func(key []string, format string, args ...any)) {
	for i, name := range files {
		if !isFile(name) {
			bad([]string{"files"}, "contains %q, which is not the path of an .md file inside the source, written with /", name)
		} else if slices.Contains(files[:i], name) {
			bad([]string{"files"}, "lists %s twice", name)
		}
	}
}

func (m *manifest) check(lines tomlfile.Lines, v *vocab.Vocabulary, problems *diag.List) {
	bad := func(key []string, format string, args ...any) {
		problems.Add(lines.Pos(key...), "%s %s", tomlfile.Key(key...), fmt.Sprintf(format, args...))
	}
	if !syntax.IsWord(m.Name) {
		bad([]string{"name"}, "must be a lower-case word; digits, - and _ may follow the first letter")
	}
	if !syntax.IsVersion(m.Version) {
		bad([]string{"version"}, "must be a semantic version such as 1.0.0")
	}
	if m.Title == "" {
		bad([]string{"title"}, "is missing")
	}
	switch strings.ToLower(m.Output) {
	case "claude.md", "claude.local.md", "agents.md":
		bad([]string{"output"}, "cannot be %s, which belongs to the repository", m.Output)
	default:
		if !isOutput(m.Output) {
			bad([]string{"output"}, "must be a file name of letters, digits, . _ and - that ends in .md")
		}
	}

	if len(m.Files) == 0 {
		bad([]string{"files"}, "must list at least one file")
	}
	checkFiles(m.Files, bad)
	for i, tag := range m.Tags {
		if !syntax.IsWord(tag) {
			bad([]string{"tags"}, "contains %q, which is not a lower-case word", tag)
		} else if slices.Contains(m.Tags[:i], tag) {
			bad([]string{"tags"}, "lists %s twice", tag)
		}
	}
	for _, role := range slices.Sorted(maps.Keys(m.Roles)) {
		key := []string{"roles", role}
		if _, ok := v.Roles[role]; !ok {
			bad(key, "is not a role; the roles are %s", syntax.List(v.Roles))
		}
		if m.Roles[role] == "" {
			bad(key, "is empty")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Params)) {
		key := []string{"params", name}
		p := m.Params[name]
		if !syntax.IsDotted(name) {
			bad(key, "must have a name of lower-case words joined by dots")
		}
		if p.Value == "" {
			bad(append(key, "value"), "is missing")
		}
		if p.Tightens != "" && p.Tightens != "up" && p.Tightens != "down" {
			bad(append(key, "tightens"), `must be "up" or "down"`)
		}
	}

	checkProfiles(m.Profiles, m.Tags, bad)

	plain := func(text string, key ...string) {
		if err := syntax.CheckPlain(text); err != nil {
			bad(key, "%s", err)
		}
	}
	plain(m.Title, "title")
	for _, role := range slices.Sorted(maps.Keys(m.Roles)) {
		plain(m.Roles[role], "roles", role)
	}
	for _, name := range slices.Sorted(maps.Keys(m.Params)) {
		plain(m.Params[name].Value, "params", name, "value")
	}
}
