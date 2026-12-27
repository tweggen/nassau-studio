package syntax

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/vocab"
)

// ResolveGroup finds out what a name means that starts with a group, and checks the rest of the
// placeholder against the vocabulary. others says how else a name can start in this kind of text.
func (ph *Placeholder) ResolveGroup(v *vocab.Vocabulary, others string) error {
	first, _, _ := strings.Cut(ph.Name, ".")
	group, ok := v.Groups[first]
	if !ok {
		return fmt.Errorf("unknown name; a placeholder starts with %s or one of the groups %s", others, List(v.Groups))
	}
	words := strings.Split(ph.Name, ".")
	notes := group.Notes
	switch {
	case len(words) == 2 && words[1] == "name":
		ph.Kind, ph.Target = GroupName, first
		return ph.takesNoArguments()
	case len(words) == 3 && words[1] == "note":
		ph.Kind, ph.Target, ph.Key = Note, first, words[2]
	case len(words) == 2 || len(words) == 4 && words[2] == "note":
		name := first + "." + words[1]
		c, ok := group.Capabilities[words[1]]
		if !ok {
			return fmt.Errorf("%s has no capability %s; it has %s", first, words[1], List(group.Capabilities))
		}
		if len(words) == 2 {
			ph.Kind, ph.Target = Call, name
			return ph.checkArguments(c)
		}
		ph.Kind, ph.Target, ph.Key = Note, name, words[3]
		notes = c.Notes
	default:
		return errors.New("unknown name; after a group stands a capability, name or note")
	}
	if !vocab.HasNote(notes, ph.Key) {
		return fmt.Errorf("%s has no note %s; it has %s, and private ones start with %s",
			ph.Target, ph.Key, List(notes), vocab.PrivateNote)
	}
	return ph.takesNoArguments()
}

func (ph *Placeholder) takesNoArguments() error {
	if len(ph.Args) > 0 {
		return errors.New("only a capability takes arguments")
	}
	return nil
}

// TakesNothing rejects arguments and an else text.
func (ph *Placeholder) TakesNothing() error {
	if ph.Else != nil {
		return errors.New("else has no effect here, because there is always something to substitute")
	}
	return ph.takesNoArguments()
}

func (ph *Placeholder) checkArguments(c *vocab.Capability) error {
	for _, name := range slices.Sorted(maps.Keys(ph.Args)) {
		values, ok := c.Args[name]
		if !ok {
			return fmt.Errorf("there is no argument %s; there are %s", name, List(c.Args))
		}
		if len(values) > 0 && !slices.Contains(values, ph.Args[name]) {
			return fmt.Errorf("%s cannot be %q; it can be %s", name, ph.Args[name], strings.Join(values, ", "))
		}
	}
	for _, name := range c.Required {
		if _, ok := ph.Args[name]; !ok {
			return fmt.Errorf("the argument %s is missing", name)
		}
	}
	return nil
}

// List names the keys of a map in their order, for a message.
func List[V any](m map[string]V) string {
	if len(m) == 0 {
		return "none"
	}
	return strings.Join(slices.Sorted(maps.Keys(m)), ", ")
}
