// Package compile turns a process source and a binding into the concrete text for one target.
package compile

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/syntax"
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

	// Name returns the display name of the group's tool. It returns false if the group is
	// unavailable, and ErrNoSpeaker if it has tools but none of them speaks for all of it.
	Name(group string) (string, bool, error)

	// Note returns a note about a capability or a group; false if nobody supplies it, which includes
	// a capability or group that is unavailable and a note that needs something unavailable.
	Note(about, key string) (string, bool, error)

	// Role returns the binding's wording for a role; false if it leaves it to the process.
	Role(role string) (string, bool)
}

// ErrNoSpeaker means that a group has rows for single capabilities only. Its name is then
// unavailable. Unlike with a group that is unavailable nobody decided that, so Compile warns when it
// makes text disappear.
var ErrNoSpeaker = errors.New("only single capabilities of this group are bound, so no adapter speaks for the group")

// Result is a compiled process.
type Result struct {
	Text     string // starts with a line that is not blank and ends with one line end
	Warnings diag.Problems
	Origin   *Origin
}

// Compile compiles the process, with what overlays add to it, for the given tags. The error is a
// diag.Problems value unless a tag is unknown.
func Compile(p *source.Process, b Binding, tags []string) (Result, error) {
	for _, tag := range tags {
		if !slices.Contains(p.Tags, tag) {
			return Result{}, fmt.Errorf("the process %s has no tag %s", p.Name, tag)
		}
	}
	if len(p.Additions) == 0 && len(p.Sections) == 0 {
		out, c, err := compile(p, b, tags)
		if err != nil {
			return Result{}, err
		}
		return c.result(out), nil
	}

	// The process has to compile without the added text, and that text cannot change what this gives.
	plain := *p
	plain.Additions, plain.Sections = nil, nil
	want, _, err := compile(&plain, b, tags)
	if err != nil {
		return Result{}, err
	}
	out, c, err := compile(p, b, tags)
	if err == nil {
		err = checkParts(out)
	}
	if err == nil {
		err = checkUnchanged(want, out)
	}
	if err != nil {
		return Result{}, err
	}
	return c.result(out), nil
}

// compile returns the lines of the output, and the compiler with what else it found.
func compile(p *source.Process, b Binding, tags []string) ([]outLine, *compiler, error) {
	c := &compiler{process: p, binding: b, tags: tags, sections: map[string]int{}}
	lines := c.chooseAll()
	c.numberHeadings(lines)
	numberLists(lines)
	out := c.substitute(lines)
	if err := c.problems.Err(); err != nil {
		return nil, nil, err
	}
	return out, c, nil
}

func (c *compiler) result(out []outLine) Result {
	return Result{join(out), c.warnings.Problems(), c.origin(out)}
}

type compiler struct {
	process  *source.Process
	binding  Binding
	tags     []string
	sections map[string]int // id to number, for the sections that are in the output
	problems diag.List
	warnings diag.List
	leftOut  []leftOut
}

// line is a source line on its way to the output.
type line struct {
	*source.Line
	section string       // for a numbered heading, the id of its section
	indent  int          // spaces to add in front, because a list marker above became wider
	lead    string       // the text of the first part, as changed by numbering
	part    *source.Node // of an overlay; nil for the text of the process

	// For Origin.
	in       string      // the id of the section that the line is in
	onlyIf   *conditions // of the innermost part that the line is in; nil if it is always there
	optional bool        // it is in an optional part
	uses     []Use
}

// conditions are the tags and capabilities that decide whether a part is there. All its lines share them,
// because a copy for each line at each level takes too long when blocks are nested deeply.
type conditions struct {
	outer *conditions // of the part around it, or nil
	own   []string    // complete when the part is chosen
	all   []string    // see list
}

// list returns the conditions from the outermost to the innermost, each of them once.
func (c *conditions) list() []string {
	if c == nil {
		return nil
	}
	if c.all == nil {
		c.all = append([]string{}, c.outer.list()...)
		for _, name := range c.own {
			if !slices.Contains(c.all, name) {
				c.all = append(c.all, name)
			}
		}
	}
	return c.all
}

// chooseAll returns the lines that apply. The sections of overlays stand after the last numbered section
// of the process and the block around it, where a heading ends its text or where all text ends.
func (c *compiler) chooseAll() []*line {
	var lines []*line
	after := -1 // the number of lines up to there
	for _, child := range c.process.Root.Children {
		lines = append(lines, c.choose(child, nil, nil)...)
		if hasSection(child) {
			after = len(lines)
		}
	}
	if after < 0 {
		after = len(lines)
	}
	for after < len(lines) && (lines[after].Level() == 0 || lines[after].Level() > 2) {
		after++
	}
	var added []*line
	for _, section := range c.process.Sections {
		added = append(added, c.choose(section, section, nil)...)
	}
	return slices.Insert(lines, after, added...)
}

func hasSection(n *source.Node) bool {
	return n.Kind == source.Section || slices.ContainsFunc(n.Children, hasSection)
}

// choose returns the lines of a node without the parts that do not apply. part is the part of an overlay
// that the node is in, or nil; outer are the conditions of the parts around the node.
func (c *compiler) choose(n, part *source.Node, outer *conditions) []*line {
	if n.Kind == source.Text {
		return []*line{{Line: n.Line, lead: n.Line.Parts[0].Text, part: part, onlyIf: outer}}
	}
	var unset []string
	for _, tag := range n.Tags {
		if !slices.Contains(c.tags, tag) {
			unset = append(unset, tag)
		}
	}
	if len(unset) > 0 {
		c.leaveOut(n, "tags not set: "+strings.Join(unset, ", "))
		return nil
	}
	onlyIf := outer
	if len(n.Tags) > 0 || n.Optional {
		onlyIf = &conditions{outer: outer}
		for _, tag := range n.Tags {
			onlyIf.own = append(onlyIf.own, "tag "+tag)
		}
	}
	before := len(c.leftOut)
	var lines []*line
	for _, child := range n.Children {
		lines = append(lines, c.choose(child, part, onlyIf)...)
	}
	if n.Kind == source.Section && part == nil {
		for _, addition := range c.process.Additions[n.ID] {
			lines = append(lines, c.choose(addition, addition, onlyIf)...)
		}
	}
	if n.Optional {
		needed, missing := c.needed(n, part, lines)
		if len(missing) > 0 {
			for _, l := range lines {
				if l.part != part && !l.Blank() {
					c.warnings.Add(l.part.Pos, "this addition is left out with the section %s, because something that the section or a block around it needs is unavailable", l.part.ID)
				}
			}
			c.leftOut = c.leftOut[:before] // it is all in this part
			c.leaveOut(n, "unavailable: "+strings.Join(missing, ", "))
			return nil
		}
		onlyIf.own = append(onlyIf.own, needed...)
	}
	if n.Kind == source.Section {
		lines[0].section = n.ID
	}
	for _, l := range lines {
		l.optional = l.optional || n.Optional
		if n.Kind == source.Section {
			l.in = n.ID
		}
	}
	return lines
}

// needed returns what an optional part depends on, and what of that is unavailable. Its inner
// parts are already chosen, so what they dropped does not count. A capability that nobody has decided
// about is reported here, because after dropping the part nothing asks for it again. Lines that an overlay
// adds to a part of the process are only asked about for that reason: what they need never counts.
func (c *compiler) needed(n, part *source.Node, lines []*line) (all, missing []string) {
	add := func(name string, ok bool) {
		if !slices.Contains(all, name) {
			all = append(all, name)
			if !ok {
				missing = append(missing, name)
			}
		}
	}
	for _, name := range n.Needs {
		add(name, c.available(n.Pos, "needs: "+name, name))
	}
	for _, l := range lines {
		// What an inner optional part needs decides only about that part, and it is there. So nothing in it is
		// unavailable, and what nobody has decided about is already reported.
		if l.optional {
			continue
		}
		own := l.part == part
		for _, text := range l.Parts {
			ph := text.Placeholder
			if ph == nil {
				continue
			}
			ok := true
			var err error
			switch ph.Kind {
			case syntax.Call:
				ok = c.available(l.Pos, "{{"+ph.Name+"}}", ph.Target)
			case syntax.GroupName:
				_, ok, err = c.binding.Name(ph.Target)
				if errors.Is(err, ErrNoSpeaker) {
					err = nil
					if ph.Else == nil && own {
						c.warnings.Add(n.Pos, "this part is dropped, because it uses {{%s}}: %s", ph.Name, ErrNoSpeaker)
					}
				}
			case syntax.Note:
				_, _, err = c.binding.Note(ph.Target, ph.Key)
			}
			if err != nil {
				c.problems.Add(l.Pos, "{{%s}}: %s", ph.Name, err)
				ok = true
			}
			if own && ph.Else == nil && (ph.Kind == syntax.Call || ph.Kind == syntax.GroupName) {
				add(ph.Name, ok)
			}
		}
	}
	return all, missing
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

// present rejects a blank text where the source relies on one; only a note may be empty.
func present(text string, err error) (string, error) {
	if err == nil && strings.TrimSpace(text) == "" {
		return "", errors.New("the adapter's text for it is empty")
	}
	return text, err
}

// value returns what replaces a placeholder, and whether that is an answer of the binding.
func (c *compiler) value(ph *syntax.Placeholder) (text string, bound bool, err error) {
	otherwise := func(err error) (string, bool, error) {
		if ph.Else != nil {
			return *ph.Else, false, nil
		}
		return "", false, err
	}
	switch ph.Kind {
	case syntax.Call:
		ok, err := c.binding.Available(ph.Target)
		if err != nil {
			return "", false, err
		}
		if !ok {
			return otherwise(errNothing)
		}
		text, err := present(c.binding.Call(ph.Target, ph.Args))
		return text, true, err
	case syntax.GroupName:
		text, ok, err := c.binding.Name(ph.Target)
		if errors.Is(err, ErrNoSpeaker) {
			return otherwise(fmt.Errorf("%w; bind the group, give an else text or use an optional-if-unbound block", err))
		}
		if err == nil && !ok {
			return otherwise(errNothing)
		}
		text, err = present(text, err)
		return text, true, err
	case syntax.Note:
		text, ok, err := c.binding.Note(ph.Target, ph.Key)
		if err == nil && !ok {
			return otherwise(nil)
		}
		return text, true, err
	case syntax.Role:
		if text, ok := c.binding.Role(ph.Target); ok {
			return text, true, nil
		}
		if text, ok := c.process.Roles[ph.Target]; ok {
			return text, false, nil
		}
		return "", false, fmt.Errorf("neither the binding nor %s has a wording for this role", source.ManifestName)
	case syntax.Param:
		return c.process.Params[ph.Target].Value, false, nil
	case syntax.SectionRef:
		if n, ok := c.sections[ph.Target]; ok {
			return fmt.Sprintf("§%d", n), false, nil
		}
		return "", false, errors.New("this section was dropped, but the text that refers to it was not")
	}
	panic("unknown kind of placeholder")
}
