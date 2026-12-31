package adapter

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/tomlfile"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// reader turns a decoded file into an adapter and collects its defects.
type reader struct {
	file       file
	lines      tomlfile.Lines
	vocabulary *vocab.Vocabulary
	problems   diag.List
	usedParams map[string]bool
}

func (r *reader) bad(key []string, format string, args ...any) {
	r.badAt(r.lines.Pos(key...), key, format, args...)
}

func (r *reader) badAt(pos diag.Pos, key []string, format string, args ...any) {
	r.problems.Add(pos, "%s %s", tomlfile.Key(key...), fmt.Sprintf(format, args...))
}

func (r *reader) read() *Adapter {
	f := r.file
	a := &Adapter{
		Name: f.Name, Version: f.Version, Params: f.Params,
		Groups: map[string]Group{}, Capabilities: map[string]Capability{},
	}
	if !syntax.IsWord(f.Name) || f.Name == Unavailable {
		r.bad([]string{"name"}, "must be a lower-case word other than %s; digits, - and _ may follow the first letter", Unavailable)
	}
	if !syntax.IsVersion(f.Version) {
		r.bad([]string{"version"}, "must be a semantic version such as 1.0.0")
	}
	r.params()
	if len(f.Capability) == 0 {
		r.bad([]string{"capability"}, "is missing; an adapter provides at least one capability")
	}

	provided := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(f.Capability)) {
		key := []string{"capability", name}
		known, ok := r.vocabulary.Capability(name)
		if !ok {
			r.bad(key, "is not in the vocabulary")
			continue
		}
		group, _, _ := strings.Cut(name, ".")
		if _, ok := f.Group[group]; !ok && !provided[group] {
			r.bad(key, "needs a table group.%s with the name of the tool", group)
		}
		provided[group] = true
		a.Capabilities[name] = r.capability(key, f.Capability[name], known)
	}
	for _, name := range slices.Sorted(maps.Keys(f.Group)) {
		key := []string{"group", name}
		known, ok := r.vocabulary.Groups[name]
		if !ok {
			r.bad(key, "is not in the vocabulary")
			continue
		}
		if !provided[name] {
			r.bad(key, "has no use, because the adapter provides no capability of this group")
		}
		g := f.Group[name]
		if g.Name == "" {
			r.bad(append(key, "name"), "is missing")
			g.Name = "?"
		}
		a.Groups[name] = Group{
			Name:  r.text(append(key, "name"), g.Name, nameText{}, nil),
			Notes: r.notes(append(key, "notes"), g.Notes, known.Notes),
		}
	}

	for _, name := range slices.Sorted(maps.Keys(f.Params)) {
		if !r.usedParams[name] {
			r.bad([]string{"params", name}, "is not used")
		}
	}
	return a
}

func (r *reader) params() {
	for _, name := range slices.Sorted(maps.Keys(r.file.Params)) {
		key := []string{"params", name}
		p := r.file.Params[name]
		if !syntax.IsWord(name) {
			r.bad(key, "must have a lower-case word as its name")
		}
		switch {
		case !p.Required && p.Default == nil:
			r.bad(key, "needs either required = true or a default")
		case p.Required && p.Default != nil:
			r.bad(key, "cannot be required and have a default")
		case p.Default != nil && *p.Default == "":
			r.bad(key, "has an empty default")
		case p.Default != nil:
			if err := syntax.CheckPlain(*p.Default); err != nil {
				r.bad(key, "%s", err)
			}
		}
		if p.Detect != "" && p.Detect != RemotePath && p.Detect != DefaultBranch {
			r.bad(append(key, "detect"), "cannot be %q; it can be %s or %s", p.Detect, RemotePath, DefaultBranch)
		}
	}
}

func (r *reader) capability(key []string, c fileCapability, known *vocab.Capability) Capability {
	used := map[string]bool{} // arguments
	broken := false
	call := func(key []string, s string, at *diag.Pos) Text {
		text := r.text(key, s, callText{known, used}, at)
		broken = broken || text == nil
		return text
	}
	result := Capability{Notes: r.notes(append(key, "notes"), c.Notes, known.Notes), Drops: c.Drops}
	if c.Call == "" {
		r.bad(append(key, "call"), "is missing")
	} else {
		result.Call = call(append(key, "call"), c.Call, nil)
	}

	variantKey := append(slices.Clone(key), "variant")
	for i, v := range c.Variant {
		pos := r.lines.Nth(i, variantKey...)
		if len(v.When) == 0 {
			r.badAt(pos, variantKey, "needs a when that is not empty")
		}
		for _, arg := range slices.Sorted(maps.Keys(v.When)) {
			values, ok := known.Args[arg]
			if v.When[arg] == "" {
				r.badAt(pos, variantKey, "when: %s is empty, but a source cannot give an empty argument", arg)
			} else if !ok {
				r.badAt(pos, variantKey, "when: there is no argument %s; there are %s", arg, syntax.List(known.Args))
			} else if len(values) > 0 && !slices.Contains(values, v.When[arg]) {
				r.badAt(pos, variantKey, "when: %s cannot be %q; it can be %s", arg, v.When[arg], strings.Join(values, ", "))
			}
			used[arg] = true
		}
		for j, earlier := range c.Variant[:i] {
			if overlap(v.When, earlier.When) {
				r.badAt(pos, variantKey, "matches some of the same calls as the variant at %s", r.lines.Nth(j, variantKey...))
			}
		}
		if v.Call == "" {
			r.badAt(pos, variantKey, "needs a call")
			continue
		}
		result.Variants = append(result.Variants, Variant{
			When: v.When,
			Call: call(append(slices.Clone(variantKey), "call"), v.Call, &pos),
		})
	}

	drops := append(slices.Clone(key), "drops")
	for i, arg := range c.Drops {
		switch _, ok := known.Args[arg]; {
		case !ok:
			r.bad(drops, "names %s, which is not an argument; there are %s", arg, syntax.List(known.Args))
		case used[arg]:
			r.bad(drops, "names %s, but the adapter uses it", arg)
		case slices.Contains(c.Drops[:i], arg):
			r.bad(drops, "names %s twice", arg)
		}
	}
	for _, arg := range slices.Sorted(maps.Keys(known.Args)) {
		// Nobody can say which arguments a text uses that could not be read.
		if !broken && !used[arg] && !slices.Contains(c.Drops, arg) {
			r.bad(key, "does not use the argument %s; use it or list it in drops", arg)
		}
	}
	return result
}

// overlap reports whether some call matches both conditions: no argument tells them apart.
func overlap(a, b map[string]string) bool {
	for arg, value := range a {
		if other, ok := b[arg]; ok && other != value {
			return false
		}
	}
	return true
}

func (r *reader) notes(key []string, notes, known map[string]string) map[string]Text {
	result := map[string]Text{}
	for _, name := range slices.Sorted(maps.Keys(notes)) {
		key := append(slices.Clone(key), name)
		if !syntax.IsWord(name) || !vocab.HasNote(known, name) {
			r.bad(key, "is not in the vocabulary; there are %s, and private ones start with %s", syntax.List(known), vocab.PrivateNote)
		}
		if notes[name] == "" {
			r.bad(key, "is empty; leave the note out")
			continue
		}
		result[name] = r.text(key, notes[name], noteText{}, nil)
	}
	return result
}

// rules decides what a kind of text may use besides parameters.
type rules interface {
	allow(ph *syntax.Placeholder) error
}

// nameText is the display name of a tool.
type nameText struct{}

func (nameText) allow(*syntax.Placeholder) error {
	return errors.New("a name can only use parameters")
}

// noteText is a note about a capability or a group.
type noteText struct{}

func (noteText) allow(ph *syntax.Placeholder) error {
	switch ph.Kind {
	case syntax.Argument:
		return errors.New("only a call can use an argument")
	case syntax.Note:
		return errors.New("an adapter cannot use a note")
	}
	return nil
}

// callText is the text of a call; it notes the arguments it uses.
type callText struct {
	capability *vocab.Capability
	used       map[string]bool
}

func (c callText) allow(ph *syntax.Placeholder) error {
	switch ph.Kind {
	case syntax.Argument:
		if _, ok := c.capability.Args[ph.Target]; !ok {
			return fmt.Errorf("there is no such argument; there are %s", syntax.List(c.capability.Args))
		}
		c.used[ph.Target] = true
	case syntax.Call:
		return errors.New("a call cannot use another capability; only a note can")
	case syntax.Note:
		return errors.New("an adapter cannot use a note")
	}
	return nil
}

// text splits a text and checks it. at is its place if that is not the place of the key.
func (r *reader) text(key []string, s string, rules rules, at *diag.Pos) Text {
	pos := r.lines.Pos(key...)
	if at != nil {
		pos = *at
	}
	if strings.ContainsAny(s, "\r\n") {
		r.badAt(pos, key, "contains a line break")
		return nil
	}
	if s != strings.TrimSpace(s) {
		r.badAt(pos, key, "starts or ends with white space")
		return nil
	}
	parts, err := syntax.Parse(s)
	if err != nil {
		r.badAt(pos, key, "%s", err)
		return nil
	}
	for _, part := range parts {
		if ph := part.Placeholder; ph != nil {
			if err := r.resolve(ph, rules); err != nil {
				r.badAt(pos, key, "{{%s}}: %s", ph.Name, err)
			}
		}
	}
	return parts
}

func (r *reader) resolve(ph *syntax.Placeholder, rules rules) error {
	first, rest, _ := strings.Cut(ph.Name, ".")
	switch first {
	case "param":
		ph.Kind, ph.Target = syntax.Param, rest
		if _, ok := r.file.Params[rest]; !ok {
			return errors.New("the parameter is not declared in params")
		}
		r.usedParams[rest] = true
		return ph.TakesNothing()
	case "arg":
		ph.Kind, ph.Target = syntax.Argument, rest
		if err := rules.allow(ph); err != nil {
			return err
		}
		return ph.TakesNothing()
	case "roles", "ref":
		return errors.New("only a process source can use this")
	}
	if err := ph.ResolveGroup(r.vocabulary, "param, arg"); err != nil {
		return err
	}
	return rules.allow(ph)
}
