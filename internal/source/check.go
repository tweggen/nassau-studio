package source

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// check resolves the names in the whole text, also in parts that some choice of tags drops, so
// that a source is either valid or not.
func (p *Process) check(v *vocab.Vocabulary, problems *diag.List) {
	ids := map[string]bool{}
	p.Root.walk(func(n *Node) {
		if n.Kind == Section {
			ids[n.ID] = true
		}
	})
	p.Root.walk(func(n *Node) {
		for _, tag := range n.Tags {
			if tag != "" && !slices.Contains(p.Tags, tag) {
				problems.Add(n.Pos, "the tag %s is not in the tags of %s", tag, ManifestName)
			}
		}
		for _, name := range n.Needs {
			if _, ok := v.Capability(name); name != "" && !ok {
				problems.Add(n.Pos, "needs: %s is not a capability", name)
			}
		}
		if n.Kind != Text {
			return
		}
		for _, part := range n.Line.Parts {
			if ph := part.Placeholder; ph != nil {
				if err := ph.resolve(p, v, ids); err != nil {
					problems.Add(n.Pos, "{{%s}}: %s", ph.Name, err)
				}
			}
		}
	})
}

func (n *Node) walk(visit func(*Node)) {
	visit(n)
	for _, c := range n.Children {
		c.walk(visit)
	}
}

// resolve finds out what the name of the placeholder means and checks the rest against it.
func (ph *Placeholder) resolve(p *Process, v *vocab.Vocabulary, ids map[string]bool) error {
	first, rest, _ := strings.Cut(ph.Name, ".")
	switch first {
	case "roles":
		ph.Kind, ph.Target = Role, rest
		if _, ok := v.Roles[rest]; !ok {
			return fmt.Errorf("there is no such role; the roles are %s", list(v.Roles))
		}
		return ph.takesNothing()
	case "param":
		ph.Kind, ph.Target = ParamRef, rest
		if _, ok := p.Params[rest]; !ok {
			return fmt.Errorf("%s has no such parameter", ManifestName)
		}
		return ph.takesNothing()
	case "ref":
		ph.Kind, ph.Target = SectionRef, rest
		if !ids[rest] {
			return fmt.Errorf("no section has this id")
		}
		return ph.takesNothing()
	case "arg":
		return fmt.Errorf("arguments can only be used in an adapter")
	}

	group, ok := v.Groups[first]
	if !ok {
		return fmt.Errorf("unknown name; a placeholder starts with roles, param, ref or one of the groups %s", list(v.Groups))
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
			return fmt.Errorf("%s has no capability %s; it has %s", first, words[1], list(group.Capabilities))
		}
		if len(words) == 2 {
			ph.Kind, ph.Target = Call, name
			return ph.checkArguments(c)
		}
		ph.Kind, ph.Target, ph.Key = Note, name, words[3]
		notes = c.Notes
	default:
		return fmt.Errorf("unknown name; after a group stands a capability, name or note")
	}
	if !vocab.HasNote(notes, ph.Key) {
		return fmt.Errorf("%s has no note %s; it has %s, and private ones start with %s",
			ph.Target, ph.Key, listOrNone(notes), vocab.PrivateNote)
	}
	return ph.takesNoArguments()
}

func (ph *Placeholder) takesNoArguments() error {
	if len(ph.Args) > 0 {
		return fmt.Errorf("only a capability takes arguments")
	}
	return nil
}

func (ph *Placeholder) takesNothing() error {
	if ph.Else != nil {
		return fmt.Errorf("else has no effect here, because there is always something to substitute")
	}
	return ph.takesNoArguments()
}

func (ph *Placeholder) checkArguments(c *vocab.Capability) error {
	for _, name := range slices.Sorted(maps.Keys(ph.Args)) {
		values, ok := c.Args[name]
		if !ok {
			return fmt.Errorf("there is no argument %s; there are %s", name, listOrNone(c.Args))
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

func listOrNone[V any](m map[string]V) string {
	if len(m) == 0 {
		return "none"
	}
	return list(m)
}
