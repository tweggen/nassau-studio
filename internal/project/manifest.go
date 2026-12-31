// Package project reads and writes the two files that say where a repository's process comes from:
// the manifest, which a person writes, and the lock, which Bahamas writes.
package project

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/gitsource"
	"go.nassau-records.de/bahamas/internal/sshsig"
	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/tomlfile"
	"go.nassau-records.de/bahamas/internal/wiring"
)

// Format is the version of both formats that this package reads.
const Format = 0

// The names of the two files, in the root of a repository.
const (
	ManifestName = ".bahamas.toml"
	LockName     = ".bahamas.lock"
)

// Manifest is what a person decides.
type Manifest struct {
	Settings

	// Signers has the key that signs each package, by the name of the adapter. The lock does not repeat it,
	// so that every command believes only what a person wrote.
	Signers map[string]sshsig.Key
}

// Settings is what the lock repeats of the manifest.
type Settings struct {
	Targets []string // sorted, at least one
	Profile string   // empty if none is chosen
	Tags    []string // sorted
	Wiring  []string // sorted; the harnesses that get packages, or none
	Source  Source
	Params  map[string]map[string]string // by adapter and name
}

// Source says where the process is. Process, Binding and Overlays are paths in the repository Git.
type Source struct {
	Git      string   `toml:"git"`
	Ref      string   `toml:"ref"`
	Process  string   `toml:"process"`
	Binding  string   `toml:"binding"`
	Overlays []string `toml:"overlays"` // sorted
}

// Equal reports whether both name the same.
func (s Source) Equal(t Source) bool {
	return s.Git == t.Git && s.Ref == t.Ref && s.Process == t.Process && s.Binding == t.Binding && slices.Equal(s.Overlays, t.Overlays)
}

// Overrides returns the parameters by their full names, such as "github.repo".
func (s Settings) Overrides() map[string]string {
	all := map[string]string{}
	for adapter, params := range s.Params {
		for name, value := range params {
			all[adapter+"."+name] = value
		}
	}
	return all
}

// Changed names the settings that differ, except the source and the wiring. These two change what is read
// from the source.
func (s Settings) Changed(from Settings) []string {
	var names []string
	if !slices.Equal(s.Targets, from.Targets) {
		names = append(names, "targets")
	}
	if s.Profile != from.Profile {
		names = append(names, "profile")
	}
	if !slices.Equal(s.Tags, from.Tags) {
		names = append(names, "tags")
	}
	if !maps.Equal(s.Overrides(), from.Overrides()) {
		names = append(names, "params")
	}
	return names
}

type manifestFile struct {
	Format  int                          `toml:"format"`
	Targets []string                     `toml:"targets"`
	Profile string                       `toml:"profile"`
	Tags    []string                     `toml:"tags"`
	Wiring  []string                     `toml:"wiring"`
	Signers map[string]string            `toml:"signers"`
	Source  Source                       `toml:"source"`
	Params  map[string]map[string]string `toml:"params"`
}

// ReadManifest reads the manifest in the directory root. It returns nil if there is none.
func ReadManifest(root string) (*Manifest, error) {
	text, found, err := target.Read(root, ManifestName)
	if err != nil || !found {
		return nil, err
	}
	return parseManifest(text)
}

// NewManifest returns the manifest with these settings and its text. The error is the one that reading the
// text would give.
func NewManifest(s Settings) (*Manifest, string, error) {
	var t tomlText
	fmt.Fprintf(&t, "format = %d\n", Format)
	t.list("targets", s.Targets)
	if s.Profile != "" {
		t.line("profile", s.Profile)
	}
	t.table("source")
	t.line("git", s.Source.Git)
	t.line("ref", s.Source.Ref)
	t.line("process", s.Source.Process)
	t.line("binding", s.Source.Binding)
	if len(s.Source.Overlays) > 0 {
		t.list("overlays", s.Source.Overlays)
	}
	for _, adapter := range slices.Sorted(maps.Keys(s.Params)) {
		t.entries("params."+adapter, s.Params[adapter], bare)
	}
	m, err := parseManifest(t.String())
	return m, t.String(), err
}

func parseManifest(text string) (*Manifest, error) {
	if sshsig.IsPrivate(text) { // before an error can repeat a part of it
		return nil, fmt.Errorf("%s: %w", ManifestName, sshsig.ErrPrivate)
	}
	data := []byte(text)
	if err := tomlfile.CheckFormat(ManifestName, data, Format); err != nil {
		return nil, err
	}
	var f manifestFile
	lines, err := tomlfile.Decode(ManifestName, data, &f)
	if err != nil {
		return nil, err
	}
	r := reader{lines: lines}
	m := Manifest{r.settings(f), r.signers(f)}
	return &m, r.problems.Err()
}

type reader struct {
	lines    tomlfile.Lines
	problems diag.List
}

func (r *reader) bad(key []string, format string, args ...any) {
	r.problems.Add(r.lines.Pos(key...), "%s %s", tomlfile.Key(key...), fmt.Sprintf(format, args...))
}

// text checks a value that is given and that a message can show.
func (r *reader) text(s string, key ...string) bool {
	if s == "" {
		r.bad(key, "is missing")
		return false
	} else if err := syntax.CheckPlain(s); err != nil {
		r.bad(key, "%s", err)
		return false
	}
	return true
}

func (r *reader) settings(f manifestFile) Settings {
	if len(f.Targets) == 0 {
		r.bad([]string{"targets"}, "must list at least one of %s", strings.Join(target.Names, ", "))
	}
	r.set([]string{"targets"}, f.Targets, func(s string) string {
		if !slices.Contains(target.Names, s) {
			return "is not a target; there are " + strings.Join(target.Names, ", ")
		}
		return ""
	})
	if r.lines.Pos("profile").Line > 0 && !syntax.IsWord(f.Profile) {
		r.bad([]string{"profile"}, "is not a lower-case word")
	}
	r.set([]string{"tags"}, f.Tags, func(s string) string {
		if !syntax.IsWord(s) {
			return "is not a lower-case word"
		}
		return ""
	})
	r.set([]string{"wiring"}, f.Wiring, func(s string) string {
		if !slices.Contains(wiring.Harnesses, s) {
			return "is not a harness that packages are for; there are " + strings.Join(wiring.Harnesses, ", ")
		}
		return ""
	})

	src := f.Source
	if src.Git == "" {
		r.bad([]string{"source", "git"}, "is missing")
	} else if err := gitsource.CheckURL(src.Git); err != nil {
		r.bad([]string{"source", "git"}, "%s", err) // without the URL, which may contain a password
	}
	if r.text(src.Ref, "source", "ref") && strings.EqualFold(src.Ref, "HEAD") { // git checks the rest when it is looked up
		r.bad([]string{"source", "ref"}, "cannot be HEAD, which means something else in every clone; name a branch or a tag")
	}
	path := func(s, name string) {
		if r.text(s, "source", name) {
			if err := gitsource.CheckPath(s); err != nil {
				r.bad([]string{"source", name}, "%s", err)
			}
		}
	}
	path(src.Process, "process")
	path(src.Binding, "binding")
	r.set([]string{"source", "overlays"}, src.Overlays, func(s string) string {
		if err := cmp.Or(syntax.CheckPlain(s), gitsource.CheckPath(s)); err != nil {
			return err.Error()
		}
		return ""
	})
	for _, adapter := range slices.Sorted(maps.Keys(f.Params)) {
		if !syntax.IsWord(adapter) {
			r.bad([]string{"params", adapter}, "must be named like an adapter, with a lower-case word")
		}
		for _, name := range slices.Sorted(maps.Keys(f.Params[adapter])) {
			if !syntax.IsWord(name) {
				r.bad([]string{"params", adapter, name}, "must have a lower-case word as its name")
			}
			r.text(f.Params[adapter][name], "params", adapter, name)
		}
	}
	return Settings{Targets: f.Targets, Profile: f.Profile, Tags: f.Tags, Wiring: f.Wiring, Source: src, Params: f.Params}
}

// signers reads the keys. Which packages there are is only known with the source or the lock.
func (r *reader) signers(f manifestFile) map[string]sshsig.Key {
	if r.lines.Pos("signers").Line > 0 && len(f.Wiring) == 0 { // also if it is empty
		r.bad([]string{"signers"}, "is there without wiring, so no package is read; remove it, or add wiring")
		return nil
	}
	keys := map[string]sshsig.Key{}
	for _, name := range slices.Sorted(maps.Keys(f.Signers)) {
		if !syntax.IsWord(name) {
			r.bad([]string{"signers", name}, "must be named like an adapter, with a lower-case word")
		}
		key, err := sshsig.ParseKey(f.Signers[name])
		if err != nil {
			r.bad([]string{"signers", name}, "cannot be used: %s", err)
		}
		keys[name] = key
	}
	return keys
}

// set checks and sorts a list in which the order has no meaning.
func (r *reader) set(key []string, items []string, defect func(string) string) {
	for i, s := range items {
		if d := defect(s); d != "" {
			r.bad(key, "contains %q, which %s", s, d)
		} else if slices.Contains(items[:i], s) {
			r.bad(key, "lists %s twice", s)
		}
	}
	slices.Sort(items)
}
