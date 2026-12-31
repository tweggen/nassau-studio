package binding

import (
	"errors"
	"fmt"
	"strings"

	"go.nassau-records.de/bahamas/internal/adapter"
	"go.nassau-records.de/bahamas/internal/compile"
	"go.nassau-records.de/bahamas/internal/syntax"
)

// For returns the binding as the compiler sees it for one of target.Names.
func (b *Binding) For(target string) compile.Binding {
	return resolver{b, b.targets[target].Roles, nil}
}

type resolver struct {
	*Binding
	roles map[string]string
	steps *[]Step // where Steps wants to know them
}

func (r resolver) Role(role string) (string, bool) {
	text, ok := r.roles[role]
	return text, ok
}

func (r resolver) Available(capability string) (bool, error) {
	a, err := r.provider(capability)
	return a != nil, err
}

// provider returns the adapter for a capability, or nil if it is unavailable.
func (r resolver) provider(capability string) (*bound, error) {
	if a, ok := r.rows[capability]; ok {
		r.step(capability, capability, a)
		return a, nil
	}
	group, _, _ := strings.Cut(capability, ".")
	a, ok := r.rows[group]
	if !ok {
		return nil, fmt.Errorf("no row of the binding %s covers %s; bind it, or write %s if that is meant",
			r.Binding.Name, capability, adapter.Unavailable)
	}
	r.step(capability, group, a)
	if a == nil {
		return nil, nil
	}
	if _, ok := a.Capabilities[capability]; !ok {
		return nil, fmt.Errorf("the binding %s has %s for %s, but that adapter does not provide %s; add a row for it, or write %s if that is meant",
			r.Binding.Name, a.alias, group, capability, adapter.Unavailable)
	}
	return a, nil
}

// speaker returns the adapter that speaks for a group, or nil if the group is unavailable.
func (r resolver) speaker(group string) (*bound, error) {
	if a, ok := r.rows[group]; ok {
		r.step(group, group, a)
		return a, nil
	}
	for name := range r.rows {
		if strings.HasPrefix(name, group+".") {
			return nil, compile.ErrNoSpeaker
		}
	}
	return nil, fmt.Errorf("no row of the binding %s covers the group %s; bind it, or write %s if that is meant",
		r.Binding.Name, group, adapter.Unavailable)
}

func (r resolver) Name(group string) (string, bool, error) {
	a, err := r.speaker(group)
	if a == nil || err != nil {
		return "", false, err
	}
	text, err := r.render(a, a.Groups[group].Name, nil)
	return text, err == nil, err
}

func (r resolver) Call(capability string, args map[string]string) (string, error) {
	a, err := r.provider(capability)
	if err != nil {
		return "", err
	}
	if a == nil {
		return "", errNothing
	}
	c := a.Capabilities[capability]
	call := c.Call
	for _, v := range c.Variants {
		if matches(v.When, args) {
			call = v.Call
		}
	}
	r.drops(c, args)
	text, err := r.render(a, call, args)
	if errors.Is(err, errNothing) {
		// The capability is there, so this is a defect. It must not look like one that is unavailable,
		// or a note that uses this call would disappear without a word.
		return "", fmt.Errorf("the call of the adapter %s for %s uses %v; that adapter needs an else text there, or the group a row",
			a.alias, capability, err)
	}
	if err != nil {
		return "", fmt.Errorf("the call of the adapter %s for %s uses %w", a.alias, capability, err)
	}
	return text, nil
}

func matches(when, args map[string]string) bool {
	for name, value := range when {
		if args[name] != value {
			return false
		}
	}
	return true
}

func (r resolver) Note(about, key string) (string, bool, error) {
	var a *bound
	var err error
	var notes map[string]adapter.Text
	if strings.Contains(about, ".") {
		if a, err = r.provider(about); a != nil {
			notes = a.Capabilities[about].Notes
		}
	} else {
		if a, err = r.speaker(about); a != nil {
			notes = a.Groups[about].Notes
		}
		if errors.Is(err, compile.ErrNoSpeaker) {
			return "", false, nil // nobody supplies the note, as for any note that is missing
		}
	}
	note, ok := notes[key]
	if err != nil || !ok {
		return "", false, err
	}
	text, err := r.render(a, note, nil)
	if errors.Is(err, errNothing) {
		return "", false, nil // the note relies on something that is not there
	}
	if err != nil {
		return "", false, fmt.Errorf("the note of the adapter %s uses %w", a.alias, err)
	}
	return text, text != "", nil // an else text can make it empty
}

// errNothing means that a text uses something that is unavailable and has no else for it.
var errNothing = errors.New("unavailable in this binding")

// render puts a text of an adapter together.
func (r resolver) render(a *bound, text adapter.Text, args map[string]string) (string, error) {
	r.params(a, text)
	var b strings.Builder
	for _, part := range text {
		ph := part.Placeholder
		if ph == nil {
			b.WriteString(part.Text)
			continue
		}
		switch ph.Kind {
		case syntax.Param:
			b.WriteString(a.params[ph.Target])
		case syntax.Argument:
			if value, ok := args[ph.Target]; ok {
				b.WriteString(value)
			} else {
				b.WriteString("<" + ph.Target + ">")
			}
		case syntax.GroupName, syntax.Call:
			value, err := r.other(ph)
			if errors.Is(err, errNothing) && ph.Else != nil {
				value, err = *ph.Else, nil
			}
			if err != nil {
				return "", fmt.Errorf("{{%s}}: %w", ph.Name, err)
			}
			b.WriteString(value)
		default:
			panic("an adapter text has a placeholder that its check should have rejected")
		}
	}
	return b.String(), nil
}

// other returns what a text of an adapter takes from the rest of the binding.
func (r resolver) other(ph *syntax.Placeholder) (string, error) {
	if ph.Kind == syntax.Call {
		return r.Call(ph.Target, ph.Args)
	}
	name, ok, err := r.Name(ph.Target)
	if errors.Is(err, compile.ErrNoSpeaker) || err == nil && !ok {
		return "", errNothing
	}
	return name, err
}
