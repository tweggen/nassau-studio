// Package binding reads a binding, which says which adapter provides each capability, and answers
// for the compiler what the source leaves open.
package binding

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/adapter"
	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/tomlfile"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// Format is the version of the binding format that this package reads.
const Format = 0

// The group that needs no row, and the adapter that then provides it.
const (
	defaultGroup   = "workspace"
	defaultAdapter = adapter.BuiltinPrefix + "git"
)

// Binding is a binding that has passed all checks, with its adapters.
type Binding struct {
	Name     string
	Adapters map[string]string // what the binding names: a directory or a built-in adapter

	// Used has the directories of the adapters that at least one row names, as in Adapters, with the name
	// that each adapter has itself.
	Used map[string]string

	rows    map[string]*bound // by group or capability; a nil value is "unavailable"
	targets map[string]section
}

// bound is an adapter with the values of its parameters.
type bound struct {
	*adapter.Adapter
	alias  string // the binding's name for it
	params map[string]string
	from   map[string]ParamSource
	noRow  bool // no row names it; it provides the default group
}

type file struct {
	Format   int                          `toml:"format"`
	Name     string                       `toml:"name"`
	Adapters map[string]string            `toml:"adapters"`
	Bind     map[string]string            `toml:"bind"`
	Params   map[string]map[string]string `toml:"params"`
	Targets  map[string]section           `toml:"targets"`
}

type section struct {
	Roles map[string]string `toml:"roles"`
}

// Load reads the binding in the given file and the adapters it names. overrides are parameters from
// the command line, such as "github.repo" to "owner/name"; they win over the ones in the file. The
// error is a diag.Problems value unless the file cannot be read or an override is wrong.
func Load(name string, overrides map[string]string, v *vocab.Vocabulary) (*Binding, error) {
	shown := filepath.ToSlash(name)
	data, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s does not exist", shown)
	} else if err != nil {
		return nil, err
	}
	return read(shown, data, onDisk(filepath.Dir(name), v), overrides, v)
}

// LoadFS is Load for a binding in fsys. Its adapters have to be in fsys too, or built in.
func LoadFS(fsys fs.FS, name string, overrides map[string]string, v *vocab.Vocabulary) (*Binding, error) {
	data, err := readFile(fsys, name)
	if err != nil {
		return nil, err
	}
	return read(name, data, inside(fsys, path.Dir(name), v), overrides, v)
}

// Param is a parameter of an adapter, and what applies if a manifest does not set it.
type Param struct {
	Detect  string // where init finds it in a checkout, as in the adapter
	Value   string // from the binding, or else the default; empty if there is neither
	Unnamed bool   // the binding uses the adapter only by default, so nothing can set the parameter
}

// Params returns the parameters of all adapters of the binding in fsys, by full names such as
// "github.repo". Load finds the defects of the binding itself.
func Params(fsys fs.FS, name string, v *vocab.Vocabulary) (map[string]Param, error) {
	data, err := readFile(fsys, name)
	if err != nil {
		return nil, err
	}
	f, _, err := decode(name, data)
	if err != nil {
		return nil, err
	}
	all := map[string]Param{}
	add := func(alias, ref string, unnamed bool) error {
		a, err := inside(fsys, path.Dir(name), v)(ref)
		if err != nil {
			return err
		}
		for param, p := range a.Params {
			value := f.Params[alias][param]
			if (value == "" || unnamed) && p.Default != nil {
				value = *p.Default
			}
			all[alias+"."+param] = Param{p.Detect, value, unnamed}
		}
		return nil
	}
	for _, alias := range slices.Sorted(maps.Keys(f.Adapters)) {
		if err := add(alias, f.Adapters[alias], false); err != nil {
			return nil, err
		}
	}
	if _, ok := f.Bind[defaultGroup]; !ok {
		return all, add(strings.TrimPrefix(defaultAdapter, adapter.BuiltinPrefix), defaultAdapter, true)
	}
	return all, nil
}

func readFile(fsys fs.FS, name string) ([]byte, error) {
	data, err := fs.ReadFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s does not exist", name)
	}
	return data, err
}

func decode(shown string, data []byte) (f file, lines tomlfile.Lines, err error) {
	if err := tomlfile.CheckFormat(shown, data, Format); err != nil {
		return f, lines, err
	}
	lines, err = tomlfile.Decode(shown, data, &f)
	return f, lines, err
}

// opener reads the adapter that a binding names.
type opener func(ref string) (*adapter.Adapter, error)

func onDisk(base string, v *vocab.Vocabulary) opener {
	return func(ref string) (*adapter.Adapter, error) { return adapter.Open(base, ref, v) }
}

func inside(fsys fs.FS, base string, v *vocab.Vocabulary) opener {
	return func(ref string) (*adapter.Adapter, error) {
		if strings.HasPrefix(ref, adapter.BuiltinPrefix) {
			return adapter.Open("", ref, v)
		}
		dir := path.Join(base, ref)
		sub, err := fs.Sub(fsys, dir)
		if err != nil {
			return nil, fmt.Errorf("%s is outside of the source", dir)
		}
		return adapter.Load(sub, dir, v)
	}
}

// read reads a binding and, with open, its adapters.
func read(shown string, data []byte, open opener, overrides map[string]string, v *vocab.Vocabulary) (*Binding, error) {
	f, lines, err := decode(shown, data)
	if err != nil {
		return nil, err
	}
	r := &reader{file: f, lines: lines, vocabulary: v, adapters: map[string]*bound{}, overrides: overrides}
	if err := r.override(overrides); err != nil {
		return nil, err
	}
	r.open(open)
	b := &Binding{Name: f.Name, Adapters: f.Adapters, Used: r.used(), rows: r.rows(), targets: f.Targets}
	r.targets()
	if !syntax.IsWord(f.Name) {
		r.bad([]string{"name"}, "must be a lower-case word; digits, - and _ may follow the first letter")
	}
	if err := r.problems.Err(); err != nil {
		return nil, err
	}
	return b, nil
}

type reader struct {
	file       file
	lines      tomlfile.Lines
	vocabulary *vocab.Vocabulary
	problems   diag.List
	adapters   map[string]*bound // by the name the binding gives them
	hasParams  map[string]bool   // which of them have a table of parameters in the file
	overrides  map[string]string // by full name
}

func (r *reader) bad(key []string, format string, args ...any) {
	r.badAt(r.lines.Pos(key...), key, format, args...)
}

func (r *reader) badAt(pos diag.Pos, key []string, format string, args ...any) {
	r.problems.Add(pos, "%s %s", tomlfile.Key(key...), fmt.Sprintf(format, args...))
}

// override puts the parameters from the command line in place of those of the file.
func (r *reader) override(overrides map[string]string) error {
	r.hasParams = map[string]bool{}
	for alias := range r.file.Params {
		r.hasParams[alias] = true
	}
	for _, full := range slices.Sorted(maps.Keys(overrides)) {
		alias, param, _ := strings.Cut(full, ".")
		if _, ok := r.file.Adapters[alias]; !ok || param == "" {
			return fmt.Errorf("parameter %s: write it as ADAPTER.NAME; the adapters of this binding are %s",
				full, syntax.List(r.file.Adapters))
		}
		if err := checkValue(overrides[full]); err != nil {
			return fmt.Errorf("parameter %s %w", full, err)
		}
		if r.file.Params == nil {
			r.file.Params = map[string]map[string]string{}
		}
		if r.file.Params[alias] == nil {
			r.file.Params[alias] = map[string]string{}
		}
		r.file.Params[alias][param] = overrides[full]
	}
	return nil
}

func checkValue(s string) error {
	if s == "" {
		return errors.New("is empty")
	}
	return syntax.CheckPlain(s)
}

// open reads the adapters and gives them their parameters.
func (r *reader) open(open opener) {
	for _, alias := range slices.Sorted(maps.Keys(r.file.Adapters)) {
		key := []string{"adapters", alias}
		ref := r.file.Adapters[alias]
		if !syntax.IsWord(alias) || alias == adapter.Unavailable {
			r.bad(key, "must have a lower-case word other than %s as its name", adapter.Unavailable)
		}
		if !strings.HasPrefix(ref, adapter.BuiltinPrefix) && (ref == "" || strings.Contains(ref, `\`) || path.IsAbs(ref) || filepath.IsAbs(ref)) {
			r.bad(key, "must be builtin:NAME or a directory relative to this file, written with /")
			continue
		}
		a, err := open(ref)
		var defects diag.Problems
		if errors.As(err, &defects) {
			for _, d := range defects {
				r.problems.Add(d.Pos, "%s", d.Message)
			}
			continue
		} else if err != nil {
			r.bad(key, "cannot be read: %s", err)
			continue
		}
		params, from := r.params(alias, a)
		r.adapters[alias] = &bound{Adapter: a, alias: alias, params: params, from: from}
	}
	for _, alias := range slices.Sorted(maps.Keys(r.file.Params)) {
		if _, ok := r.file.Adapters[alias]; !ok {
			r.bad([]string{"params", alias}, "is for an adapter that this binding does not have; it has %s", syntax.List(r.file.Adapters))
		}
	}
}

// params returns the parameters of an adapter, and where each value comes from.
func (r *reader) params(alias string, a *adapter.Adapter) (map[string]string, map[string]ParamSource) {
	given := r.file.Params[alias]
	for _, name := range slices.Sorted(maps.Keys(given)) {
		key := []string{"params", alias, name}
		if _, ok := a.Params[name]; !ok {
			r.bad(key, "is not a parameter of the adapter %s; it has %s", a.Name, syntax.List(a.Params))
		} else if err := checkValue(given[name]); err != nil {
			r.bad(key, "%s", err)
		}
	}
	values, from := map[string]string{}, map[string]ParamSource{}
	for _, name := range slices.Sorted(maps.Keys(a.Params)) {
		if value, ok := given[name]; ok {
			values[name], from[name] = value, FromBinding
			if _, ok := r.overrides[alias+"."+name]; ok {
				from[name] = FromOverride
			}
		} else if p := a.Params[name]; p.Default != nil {
			values[name], from[name] = *p.Default, FromDefault
		} else {
			key := []string{"params", alias, name}
			pos := r.lines.Pos("adapters", alias)
			if r.hasParams[alias] {
				pos = r.lines.Pos(key...)
			}
			r.badAt(pos, key, "is missing; the adapter %s requires it", a.Name)
		}
	}
	return values, from
}

func (r *reader) used() map[string]string {
	used := map[string]string{}
	for _, alias := range r.file.Bind {
		ref := r.file.Adapters[alias]
		if a := r.adapters[alias]; a != nil && !strings.HasPrefix(ref, adapter.BuiltinPrefix) {
			used[ref] = a.Name
		}
	}
	return used
}

// rows reads who provides what.
func (r *reader) rows() map[string]*bound {
	rows := map[string]*bound{}
	for _, name := range slices.Sorted(maps.Keys(r.file.Bind)) {
		key := []string{"bind", name}
		_, isGroup := r.vocabulary.Groups[name]
		if _, ok := r.vocabulary.Capability(name); !ok && !isGroup {
			r.bad(key, "is neither a group nor a capability")
			continue
		}
		alias := r.file.Bind[name]
		if alias == adapter.Unavailable {
			rows[name] = nil
			continue
		}
		if _, ok := r.file.Adapters[alias]; !ok {
			r.bad(key, "names %q, which is neither %s nor in adapters; there are %s", alias, adapter.Unavailable, syntax.List(r.file.Adapters))
			continue
		}
		a := r.adapters[alias]
		if a == nil {
			continue // its defects are already reported
		}
		if _, ok := a.Groups[name]; isGroup && !ok {
			r.bad(key, "names %s, which provides nothing of this group", alias)
		} else if _, ok := a.Capabilities[name]; !isGroup && !ok {
			r.bad(key, "names %s, which does not provide this capability", alias)
		}
		rows[name] = a
	}
	if _, ok := rows[defaultGroup]; !ok {
		a, err := adapter.Open("", defaultAdapter, r.vocabulary)
		if err != nil {
			panic(err) // The adapter is part of the binary, and a test reads it.
		}
		params, from := r.params("", a)
		rows[defaultGroup] = &bound{Adapter: a, alias: a.Name, params: params, from: from, noRow: true}
	}
	return rows
}

func (r *reader) targets() {
	for _, name := range slices.Sorted(maps.Keys(r.file.Targets)) {
		if !slices.Contains(target.Names, name) {
			r.bad([]string{"targets", name}, "is not a target; there are %s", strings.Join(target.Names, ", "))
		}
		roles := r.file.Targets[name].Roles
		for _, role := range slices.Sorted(maps.Keys(roles)) {
			key := []string{"targets", name, "roles", role}
			if _, ok := r.vocabulary.Roles[role]; !ok {
				r.bad(key, "is not a role; the roles are %s", syntax.List(r.vocabulary.Roles))
			} else if err := checkValue(roles[role]); err != nil {
				r.bad(key, "%s", err)
			}
		}
	}
}
