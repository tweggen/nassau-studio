// Package compile turns a process source and a binding into the concrete text for one target.
package compile

import (
	"errors"
	"fmt"
	"slices"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/source"
)

// Binding answers what the source leaves open, for one target. Every text it returns is a single
// line. An error means that the binding or an adapter is defective or incomplete; it is reported
// at the place in the source that asked.
type Binding interface {
	// Available reports whether a capability can be used. If no row of the binding covers the
	// capability, that is an error: unbound is not the same as unavailable.
	Available(capability string) (bool, error)

	// Call returns how to use an available capability.
	Call(capability string, args map[string]string) (string, error)

	// Name returns the display name of the group's tool; false if no adapter speaks for the group.
	Name(group string) (string, bool, error)

	// Note returns a note about a capability or a group; false if nobody supplies it, which includes
	// a capability or group that is unavailable and a note that needs something unavailable.
	Note(about, key string) (string, bool, error)

	// Role returns the binding's wording for a role; false if it leaves it to the process.
	Role(role string) (string, bool)
}

// Compile returns the text of the process for the given tags. It starts with the first line that
// is not blank and ends with one line end. The error is a diag.Problems value unless a tag is
// unknown.
func Compile(p *source.Process, b Binding, tags []string) (string, error) {
	for _, tag := range tags {
		if !slices.Contains(p.Tags, tag) {
			return "", fmt.Errorf("the process %s has no tag %s", p.Name, tag)
		}
	}
	c := &compiler{process: p, binding: b, tags: tags, sections: map[string]int{}}
	lines := c.choose(p.Root)
	c.numberHeadings(lines)
	numberLists(lines)
	text := c.substitute(lines)
	if err := c.problems.Err(); err != nil {
		return "", err
	}
	return text, nil
}

type compiler struct {
	process  *source.Process
	binding  Binding
	tags     []string
	sections map[string]int // id to number, for the sections that are in the output
	problems diag.List
}

// line is a source line on its way to the output.
type line struct {
	*source.Line
	section string // for a numbered heading, the id of its section
	indent  int    // spaces to add in front, because a list marker above became wider
	lead    string // the text of the first part, as changed by numbering
}

// choose returns the lines of a node without the parts that do not apply.
func (c *compiler) choose(n *source.Node) []*line {
	if n.Kind == source.Text {
		return []*line{{Line: n.Line, lead: n.Line.Parts[0].Text}}
	}
	for _, tag := range n.Tags {
		if !slices.Contains(c.tags, tag) {
			return nil
		}
	}
	var lines []*line
	for _, child := range n.Children {
		lines = append(lines, c.choose(child)...)
	}
	if n.Optional && !c.served(n, lines) {
		return nil
	}
	if n.Kind == source.Section {
		lines[0].section = n.ID
	}
	return lines
}

// served reports whether everything is available that an optional part depends on. Its inner
// parts are already chosen, so what they dropped does not count.
func (c *compiler) served(n *source.Node, lines []*line) bool {
	served := true
	for _, name := range n.Needs {
		served = c.available(n.Pos, "needs: "+name, name) && served
	}
	for _, l := range lines {
		for _, part := range l.Parts {
			ph := part.Placeholder
			if ph == nil || ph.Else != nil {
				continue
			}
			switch ph.Kind {
			case source.Call:
				served = c.available(l.Pos, "{{"+ph.Name+"}}", ph.Target) && served
			case source.GroupName:
				_, ok, err := c.binding.Name(ph.Target)
				if err != nil {
					c.problems.Add(l.Pos, "{{%s}}: %s", ph.Name, err)
				}
				served = (ok || err != nil) && served
			}
		}
	}
	return served
}

// available treats a capability without an answer as available, so that the only complaint is the
// one about the missing answer.
func (c *compiler) available(pos diag.Pos, asked, capability string) bool {
	ok, err := c.binding.Available(capability)
	if err != nil {
		c.problems.Add(pos, "%s: %s", asked, err)
		return true
	}
	return ok
}

// errNothing means that there is nothing to substitute, and that the source has no text for it.
var errNothing = errors.New("unavailable in this binding; give it an else text or put it in an optional-if-unbound block")

// present rejects an empty text where the source relies on one; only a note may be empty.
func present(text string, err error) (string, error) {
	if err == nil && text == "" {
		return "", errors.New("the adapter's text for it is empty")
	}
	return text, err
}

// value returns what replaces a placeholder.
func (c *compiler) value(ph *source.Placeholder) (string, error) {
	otherwise := func(err error) (string, error) {
		if ph.Else != nil {
			return *ph.Else, nil
		}
		return "", err
	}
	switch ph.Kind {
	case source.Call:
		ok, err := c.binding.Available(ph.Target)
		if err != nil {
			return "", err
		}
		if !ok {
			return otherwise(errNothing)
		}
		text, err := c.binding.Call(ph.Target, ph.Args)
		return present(text, err)
	case source.GroupName:
		text, ok, err := c.binding.Name(ph.Target)
		if err == nil && !ok {
			return otherwise(errNothing)
		}
		return present(text, err)
	case source.Note:
		text, ok, err := c.binding.Note(ph.Target, ph.Key)
		if err == nil && !ok {
			return otherwise(nil)
		}
		return text, err
	case source.Role:
		if text, ok := c.binding.Role(ph.Target); ok {
			return text, nil
		}
		if text, ok := c.process.Roles[ph.Target]; ok {
			return text, nil
		}
		return "", fmt.Errorf("neither the binding nor %s has a wording for this role", source.ManifestName)
	case source.ParamRef:
		return c.process.Params[ph.Target].Value, nil
	case source.SectionRef:
		if n, ok := c.sections[ph.Target]; ok {
			return fmt.Sprintf("§%d", n), nil
		}
		return "", errors.New("this section was dropped, but the text that refers to it was not")
	}
	panic("unknown kind of placeholder")
}
