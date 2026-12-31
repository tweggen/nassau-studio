package source

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// ids returns the sections of the process, without those of overlays, and where they are.
func (p *Process) ids() map[string]diag.Pos {
	ids := map[string]diag.Pos{}
	p.Root.Walk(func(n *Node) {
		if n.Kind == Section {
			ids[n.ID] = n.Pos
		}
	})
	return ids
}

// check resolves the names in the whole text below root, also in parts that some choice of tags drops,
// so that a source is either valid or not. The text can refer to the sections in ids.
func (p *Process) check(root *Node, ids map[string]diag.Pos, v *vocab.Vocabulary, problems *diag.List) {
	root.Walk(func(n *Node) {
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
				if err := p.resolve(ph, v, ids); err != nil {
					problems.Add(n.Pos, "{{%s}}: %s", ph.Name, err)
				}
			}
		}
	})
}

// Walk visits a node and everything in it, in the order of the text.
func (n *Node) Walk(visit func(*Node)) {
	visit(n)
	for _, c := range n.Children {
		c.Walk(visit)
	}
}

// resolve finds out what the name of a placeholder means and checks the rest against it.
func (p *Process) resolve(ph *syntax.Placeholder, v *vocab.Vocabulary, ids map[string]diag.Pos) error {
	first, rest, _ := strings.Cut(ph.Name, ".")
	switch first {
	case "roles":
		ph.Kind, ph.Target = syntax.Role, rest
		if _, ok := v.Roles[rest]; !ok {
			return fmt.Errorf("there is no such role; the roles are %s", syntax.List(v.Roles))
		}
		return ph.TakesNothing()
	case "param":
		ph.Kind, ph.Target = syntax.Param, rest
		if _, ok := p.Params[rest]; !ok {
			return fmt.Errorf("%s has no such parameter", ManifestName)
		}
		return ph.TakesNothing()
	case "ref":
		ph.Kind, ph.Target = syntax.SectionRef, rest
		if _, ok := ids[rest]; !ok {
			return errors.New("no section has this id")
		}
		return ph.TakesNothing()
	case "arg":
		return errors.New("arguments can only be used in an adapter")
	}

	return ph.ResolveGroup(v, "roles, param, ref")
}
