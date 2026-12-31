package project

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/gitsource"
	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/tomlfile"
)

// Builtin stands in the lock for the digest of an adapter that is part of the binary.
const Builtin = "builtin"

// Lock says exactly what the outputs were compiled from.
type Lock struct {
	Bahamas string // the version that wrote the lock; only information
	Settings
	Commit   string
	Process  Process
	Binding  Binding
	Overlays map[string]string // digests, by path in the source
	Adapters map[string]string // digests, by the name the binding gives the adapter
	Packages map[string]string // digests of the signed texts, by the name of the adapter itself
	Outputs  map[string]string // digests, by path
}

// Process is what the lock says about the process.
type Process struct {
	Name    string `toml:"name"`
	Version string `toml:"version"`
	Output  string `toml:"output"`
	Digest  string `toml:"sha256"`
}

// Binding is what the lock says about the binding.
type Binding struct {
	Name   string `toml:"name"`
	Digest string `toml:"sha256"`
}

type lockFile struct {
	Format  int      `toml:"format"`
	Bahamas string   `toml:"bahamas"`
	Targets []string `toml:"targets"`
	Profile string   `toml:"profile"`
	Tags    []string `toml:"tags"`
	Wiring  []string `toml:"wiring"`
	Source  struct {
		Git      string   `toml:"git"`
		Ref      string   `toml:"ref"`
		Process  string   `toml:"process"`
		Binding  string   `toml:"binding"`
		Overlays []string `toml:"overlays"`
		Commit   string   `toml:"commit"`
	} `toml:"source"`
	Params   map[string]map[string]string `toml:"params"`
	Process  Process                      `toml:"process"`
	Binding  Binding                      `toml:"binding"`
	Overlays map[string]string            `toml:"overlays"`
	Adapters map[string]string            `toml:"adapters"`
	Packages map[string]string            `toml:"packages"`
	Outputs  map[string]string            `toml:"outputs"`
}

var isDigest = regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString

// ReadLock reads the lock in the directory root and returns it with its text. It returns nil if
// there is none.
func ReadLock(root string) (*Lock, string, error) {
	text, found, err := target.Read(root, LockName)
	if err != nil || !found {
		return nil, "", err
	}
	data := []byte(text)
	if err := tomlfile.CheckFormat(LockName, data, Format); err != nil {
		return nil, "", err
	}
	l, err := parseLock(data)
	if err != nil {
		return nil, "", fmt.Errorf("%w\nIf a merge left conflict marks in %s, or if it was edited, delete it and run bahamas upgrade", err, LockName)
	}
	return l, text, nil
}

func parseLock(data []byte) (*Lock, error) {
	var f lockFile
	lines, err := tomlfile.Decode(LockName, data, &f)
	if err != nil {
		return nil, err
	}
	r := reader{lines: lines}
	src := f.Source
	l := &Lock{
		Bahamas: f.Bahamas,
		Settings: r.settings(manifestFile{
			Targets: f.Targets, Profile: f.Profile, Tags: f.Tags, Wiring: f.Wiring, Params: f.Params,
			Source: Source{src.Git, src.Ref, src.Process, src.Binding, src.Overlays},
		}),
		Commit: src.Commit, Process: f.Process, Binding: f.Binding,
		Overlays: f.Overlays, Adapters: f.Adapters, Packages: f.Packages, Outputs: f.Outputs,
	}

	digest := func(s string, key ...string) {
		if !isDigest(s) {
			r.bad(key, "is not a SHA-256 digest in lower case")
		}
	}
	path := func(s string, key ...string) {
		if err := gitsource.CheckPath(s); err != nil {
			r.bad(key, "is not a path in this repository")
		}
	}
	r.text(l.Bahamas, "bahamas")
	if err := gitsource.CheckCommit(l.Commit); err != nil {
		r.bad([]string{"source", "commit"}, "%s", err)
	}
	if !syntax.IsWord(l.Process.Name) {
		r.bad([]string{"process", "name"}, "is not a lower-case word")
	}
	if !syntax.IsVersion(l.Process.Version) {
		r.bad([]string{"process", "version"}, "is not a semantic version")
	}
	path(l.Process.Output, "process", "output")
	digest(l.Process.Digest, "process", "sha256")
	r.text(l.Binding.Name, "binding", "name")
	digest(l.Binding.Digest, "binding", "sha256")
	if !slices.Equal(slices.Sorted(maps.Keys(l.Overlays)), l.Source.Overlays) {
		r.bad([]string{"overlays"}, "does not have the same overlays as source.overlays")
	}
	for _, name := range slices.Sorted(maps.Keys(l.Overlays)) {
		digest(l.Overlays[name], "overlays", name)
	}
	for _, name := range slices.Sorted(maps.Keys(l.Adapters)) {
		if l.Adapters[name] != Builtin {
			digest(l.Adapters[name], "adapters", name)
		}
	}
	if (len(l.Wiring) == 0) != (len(l.Packages) == 0) {
		r.bad([]string{"packages"}, "and wiring can only be there together")
	}
	for _, name := range slices.Sorted(maps.Keys(l.Packages)) {
		if !syntax.IsWord(name) { // it becomes a part of paths
			r.bad([]string{"packages", name}, "is not named like an adapter, with a lower-case word")
		}
		digest(l.Packages[name], "packages", name)
	}
	for _, name := range slices.Sorted(maps.Keys(l.Outputs)) {
		path(name, "outputs", name)
		digest(l.Outputs[name], "outputs", name)
	}
	return l, r.problems.Err()
}

// tomlText is a file on its way to being written.
type tomlText struct{ strings.Builder }

func (t *tomlText) line(key, value string) { fmt.Fprintf(t, "%s = %s\n", key, syntax.Quote(value)) }

func (t *tomlText) list(key string, items []string) {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = syntax.Quote(s)
	}
	fmt.Fprintf(t, "%s = [%s]\n", key, strings.Join(quoted, ", "))
}

func (t *tomlText) table(name string) { fmt.Fprintf(t, "\n[%s]\n", name) }

// entries writes a table, unless it is empty.
func (t *tomlText) entries(name string, m map[string]string, key func(string) string) {
	if len(m) == 0 {
		return
	}
	t.table(name)
	for _, k := range slices.Sorted(maps.Keys(m)) {
		t.line(key(k), m[k])
	}
}

func bare(s string) string { return s } // for keys that are words, which need no quotes

// String returns the text of the lock. The same lock always has the same text.
func (l Lock) String() string {
	var t tomlText
	t.WriteString("# Written by bahamas. Do not edit; run bahamas upgrade.\n")
	fmt.Fprintf(&t, "format = %d\n", Format)
	t.line("bahamas", l.Bahamas)
	t.list("targets", l.Targets)
	if l.Profile != "" {
		t.line("profile", l.Profile)
	}
	t.list("tags", l.Tags)
	if len(l.Wiring) > 0 {
		t.list("wiring", l.Wiring)
	}
	t.table("source")
	t.line("git", l.Source.Git)
	t.line("ref", l.Source.Ref)
	t.line("process", l.Source.Process)
	t.line("binding", l.Source.Binding)
	if len(l.Source.Overlays) > 0 {
		t.list("overlays", l.Source.Overlays)
	}
	t.line("commit", l.Commit)
	for _, adapter := range slices.Sorted(maps.Keys(l.Params)) {
		t.entries("params."+adapter, l.Params[adapter], bare)
	}
	t.table("process")
	t.line("name", l.Process.Name)
	t.line("version", l.Process.Version)
	t.line("output", l.Process.Output)
	t.line("sha256", l.Process.Digest)
	t.table("binding")
	t.line("name", l.Binding.Name)
	t.line("sha256", l.Binding.Digest)
	t.entries("overlays", l.Overlays, syntax.Quote)
	t.entries("adapters", l.Adapters, bare)
	t.entries("packages", l.Packages, bare)
	t.entries("outputs", l.Outputs, syntax.Quote)
	return t.String()
}
