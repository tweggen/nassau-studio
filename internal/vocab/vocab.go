// Package vocab holds the capability vocabulary: what a process can name and an adapter can
// provide.
package vocab

import (
	_ "embed"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/pelletier/go-toml/v2"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/tomlfile"
)

// PrivateNote starts the note keys that need no entry in the vocabulary.
const PrivateNote = "x_"

// Vocabulary is the set of capabilities, by group, and of roles.
type Vocabulary struct {
	Roles  map[string]string // name to description
	Groups map[string]*Group
}

// Group is a kind of tool, such as the tracker.
type Group struct {
	About        string
	Notes        map[string]string // key to description
	Capabilities map[string]*Capability
}

// Capability is something a process can ask for.
type Capability struct {
	About    string
	Args     map[string][]string // name to permitted values; no values means any text
	Required []string
	Notes    map[string]string
}

//go:embed vocabulary.toml
var builtin []byte

// Builtin returns the vocabulary of this version of Bahamas.
var Builtin = sync.OnceValue(func() *Vocabulary {
	v, err := Parse("vocabulary.toml", builtin)
	if err != nil {
		panic(err) // The file is part of the binary, and a test parses it.
	}
	return v
})

// Capability finds a capability by its full name, such as "tracker.claim".
func (v *Vocabulary) Capability(name string) (*Capability, bool) {
	group, short, _ := strings.Cut(name, ".")
	g, ok := v.Groups[group]
	if !ok {
		return nil, false
	}
	c, ok := g.Capabilities[short]
	return c, ok
}

// HasNote reports whether a note key can be used with the given notes.
func HasNote(notes map[string]string, key string) bool {
	_, ok := notes[key]
	return ok || strings.HasPrefix(key, PrivateNote)
}

type rawGroup struct {
	About      string                    `toml:"about"`
	Notes      map[string]string         `toml:"notes"`
	Capability map[string]*rawCapability `toml:"capability"`
}

type rawCapability struct {
	About    string            `toml:"about"`
	Args     map[string]any    `toml:"args"`
	Required []string          `toml:"required"`
	Notes    map[string]string `toml:"notes"`
}

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// First words of placeholders that are not groups, and names that mean something else after a group.
var (
	reservedGroups       = []string{"arg", "param", "ref", "roles"}
	reservedCapabilities = []string{"name", "note"}
)

// Parse reads a vocabulary. The name of the file is only used in errors.
func Parse(file string, data []byte) (*Vocabulary, error) {
	var tables map[string]any
	if _, err := tomlfile.Decode(file, data, &tables, &struct{}{}); err != nil {
		return nil, err
	}
	v := &Vocabulary{Groups: map[string]*Group{}}
	var problems diag.List
	at := diag.Pos{File: file}
	for _, name := range slices.Sorted(maps.Keys(tables)) {
		// Every table has the same form except for roles, so each is written out and decoded by
		// itself. That loses the lines, which is no harm for a file that is part of the binary.
		data, err := toml.Marshal(tables[name])
		if err != nil {
			problems.Add(at, "%s: %s", name, err)
			continue
		}
		if name == "roles" {
			if _, err := tomlfile.Decode(file, data, &v.Roles, &struct{}{}); err != nil {
				problems.Add(at, "%s: %s", name, err)
			}
			continue
		}
		var raw rawGroup
		if _, err := tomlfile.Decode(file, data, &raw, &struct{}{}); err != nil {
			problems.Add(at, "%s: %s", name, err)
			continue
		}
		v.Groups[name] = convert(name, raw, func(format string, args ...any) {
			problems.Add(at, "%s: %s", name, fmt.Sprintf(format, args...))
		})
	}
	if err := problems.Err(); err != nil {
		return nil, err
	}
	return v, nil
}

func convert(name string, raw rawGroup, problem func(string, ...any)) *Group {
	if !identifier.MatchString(name) || slices.Contains(reservedGroups, name) {
		problem("not a possible group name")
	}
	if raw.About == "" {
		problem("about is missing")
	}
	checkNotes("", raw.Notes, problem)
	g := &Group{About: raw.About, Notes: raw.Notes, Capabilities: map[string]*Capability{}}
	for _, short := range slices.Sorted(maps.Keys(raw.Capability)) {
		rc := raw.Capability[short]
		if !identifier.MatchString(short) || slices.Contains(reservedCapabilities, short) {
			problem("%s: not a possible capability name", short)
		}
		if rc.About == "" {
			problem("%s: about is missing", short)
		}
		checkNotes(short+": ", rc.Notes, problem)
		c := &Capability{About: rc.About, Args: map[string][]string{}, Required: rc.Required, Notes: rc.Notes}
		for _, arg := range slices.Sorted(maps.Keys(rc.Args)) {
			if !identifier.MatchString(arg) {
				problem("%s: %s is not a possible argument name", short, arg)
			}
			values, ok := permitted(rc.Args[arg])
			if !ok {
				problem(`%s: argument %s must be "text" or a list of words`, short, arg)
			}
			c.Args[arg] = values
		}
		for _, arg := range rc.Required {
			if _, ok := c.Args[arg]; !ok {
				problem("%s: required argument %s is not in args", short, arg)
			}
		}
		g.Capabilities[short] = c
	}
	return g
}

func checkNotes(prefix string, notes map[string]string, problem func(string, ...any)) {
	for _, key := range slices.Sorted(maps.Keys(notes)) {
		if !identifier.MatchString(key) || strings.HasPrefix(key, PrivateNote) {
			problem("%s%s is not a possible note key", prefix, key)
		}
		if notes[key] == "" {
			problem("%snote %s has no description", prefix, key)
		}
	}
}

func permitted(raw any) ([]string, bool) {
	if raw == "text" {
		return nil, true
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, false
	}
	values := make([]string, len(list))
	for i, item := range list {
		s, ok := item.(string)
		if !ok || !identifier.MatchString(s) {
			return nil, false
		}
		values[i] = s
	}
	return values, true
}
