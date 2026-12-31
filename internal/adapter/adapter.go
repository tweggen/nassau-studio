// Package adapter reads adapters. An adapter says how one tool provides capabilities. It is data;
// nothing in it is executed.
package adapter

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/tomlfile"
	"go.nassau-records.de/bahamas/internal/vocab"
)

const (
	// Format is the version of the adapter format that this package reads.
	Format = 0

	// FileName is the file that makes a directory an adapter.
	FileName = "adapter.toml"

	// BuiltinPrefix starts the name of an adapter that is part of the binary.
	BuiltinPrefix = "builtin:"

	// Unavailable is what a binding writes in place of an adapter. No adapter can have this name.
	Unavailable = "unavailable"
)

// Adapter is an adapter that has passed all checks.
type Adapter struct {
	Name         string
	Version      string
	Params       map[string]Param
	Groups       map[string]Group      // for every group with a capability below
	Capabilities map[string]Capability // by full name, such as "tracker.claim"
}

// Param is a value that the binding sets for an adapter.
type Param struct {
	Required bool    `toml:"required"`
	Default  *string `toml:"default"` // nil exactly if the parameter is required
	Detect   string  `toml:"detect"`  // where init finds it in a checkout: one of the names below, or empty
}

// Where a parameter can come from.
const (
	RemotePath    = "remote-path"    // the path in the address of the remote origin
	DefaultBranch = "default-branch" // the branch that refs/remotes/origin/HEAD names
)

// Text is a text of an adapter, split into literal text and placeholders.
type Text []syntax.Part

// Group is what an adapter says about its tool in the role of a group.
type Group struct {
	Name  Text
	Notes map[string]Text
}

// Capability is how a tool provides a capability.
type Capability struct {
	Call     Text
	Variants []Variant
	Notes    map[string]Text
	Drops    []string // the arguments that the tool cannot take
}

// Variant replaces the call when all the given arguments have the given values.
type Variant struct {
	When map[string]string
	Call Text
}

type file struct {
	Format     int                       `toml:"format"`
	Name       string                    `toml:"name"`
	Version    string                    `toml:"version"`
	Params     map[string]Param          `toml:"params"`
	Group      map[string]fileGroup      `toml:"group"`
	Capability map[string]fileCapability `toml:"capability"`
}

type fileGroup struct {
	Name  string            `toml:"name"`
	Notes map[string]string `toml:"notes"`
}

type fileCapability struct {
	Call    string            `toml:"call"`
	Drops   []string          `toml:"drops"`
	Notes   map[string]string `toml:"notes"`
	Variant []fileVariant     `toml:"variant"`
}

type fileVariant struct {
	When map[string]string `toml:"when"`
	Call string            `toml:"call"`
}

//go:embed builtin
var builtin embed.FS

// Open reads the adapter that ref names: "builtin:" and a name, or a directory relative to base,
// written with /. The error is a diag.Problems value if the adapter was found but is defective.
func Open(base, ref string, v *vocab.Vocabulary) (*Adapter, error) {
	if name, ok := strings.CutPrefix(ref, BuiltinPrefix); ok {
		if dir, err := fs.Sub(builtin, path.Join("builtin", name)); err == nil && syntax.IsWord(name) {
			if _, err := fs.Stat(dir, FileName); err == nil {
				return Load(dir, ref, v)
			}
		}
		return nil, fmt.Errorf("there is no built-in adapter %q; there are %s", name, strings.Join(Builtins(), ", "))
	}
	dir := filepath.Join(base, filepath.FromSlash(ref))
	return Load(os.DirFS(dir), filepath.ToSlash(dir), v)
}

// Builtins returns the names of the adapters that are part of the binary.
func Builtins() []string {
	entries, err := builtin.ReadDir("builtin")
	if err != nil {
		panic(err) // The directory is part of the binary.
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

// Load reads the adapter in fsys. dir is how errors name that directory. The error is a
// diag.Problems value if the file could be read but is defective.
func Load(fsys fs.FS, dir string, v *vocab.Vocabulary) (*Adapter, error) {
	name := path.Join(dir, FileName)
	data, err := fs.ReadFile(fsys, FileName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s does not exist", name)
	} else if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if err := tomlfile.CheckFormat(name, data, Format); err != nil {
		return nil, err
	}
	var f file
	lines, err := tomlfile.Decode(name, data, &f)
	if err != nil {
		return nil, err
	}
	r := &reader{file: f, lines: lines, vocabulary: v, usedParams: map[string]bool{}}
	a := r.read()
	if err := r.problems.Err(); err != nil {
		return nil, err
	}
	return a, nil
}

// PrivateNotes returns the full names of the notes that are not in the vocabulary.
func (a *Adapter) PrivateNotes() []string {
	var names []string
	collect := func(about string, notes map[string]Text) {
		for key := range notes {
			if strings.HasPrefix(key, vocab.PrivateNote) {
				names = append(names, about+".note."+key)
			}
		}
	}
	for name, g := range a.Groups {
		collect(name, g.Notes)
	}
	for name, c := range a.Capabilities {
		collect(name, c.Notes)
	}
	slices.Sort(names)
	return names
}

// Provides returns the short names of the capabilities of a group that the adapter provides.
func (a *Adapter) Provides(group string) []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(a.Capabilities)) {
		if g, short, _ := strings.Cut(name, "."); g == group {
			names = append(names, short)
		}
	}
	return names
}
