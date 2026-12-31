package compile

import (
	"strings"

	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/syntax"
)

// Origin says where a compiled text comes from and what is not in it. It is written down while compiling,
// so that it cannot say anything else than what the text shows.
type Origin struct {
	Lines   []Line // one for each line of the text
	LeftOut []LeftOut
}

// Line says where a line comes from.
type Line struct {
	Source  *source.Line // nil for a blank line outside of code, which can stand for several or for none
	Part    *source.Node // the part of an overlay that it is in, or nil
	Section string       // the id of the section that it is in, or empty
	Number  int          // of that section
	OnlyIf  []string     // the tags and capabilities that decide whether it is there
	Uses    []Use        // its placeholders
}

// Use is a placeholder that was replaced. If Bound is not set, the binding has no answer, so the text comes
// from the process or is nothing.
type Use struct {
	*syntax.Placeholder
	Bound bool
}

// LeftOut is text of a source that is not in the output: a part of it, or a line of which nothing is left.
type LeftOut struct {
	Lines  []*source.Line // without blank ones; at least one
	Reason string
}

func (c *compiler) origin(out []outLine) *Origin {
	o := &Origin{LeftOut: c.leftOut}
	for _, l := range out {
		line := Line{Part: l.part}
		if from := l.from; from != nil {
			line = Line{
				Source: from.Line, Part: from.part, Section: from.in, Number: c.sections[from.in],
				OnlyIf: from.onlyIf, Uses: from.uses,
			}
		}
		o.Lines = append(o.Lines, line)
	}
	return o
}

// leaveOut records that a part is left out, and with it what overlays add to the sections in it.
func (c *compiler) leaveOut(n *source.Node, reason string) {
	var lines []*source.Line
	var sections []string
	n.Walk(func(n *source.Node) {
		if n.Kind == source.Text && !n.Line.Blank() {
			lines = append(lines, n.Line)
		}
		if n.Kind == source.Section {
			sections = append(sections, n.ID)
		}
	})
	if len(lines) > 0 {
		c.leftOut = append(c.leftOut, LeftOut{lines, reason})
	}
	for _, id := range sections {
		for _, addition := range c.process.Additions[id] {
			c.leaveOut(addition, "the section "+id+" is left out")
		}
	}
}

// leaveOutLine records a line of which nothing is left.
func (c *compiler) leaveOutLine(l *line) {
	var names []string
	for _, use := range l.uses {
		names = append(names, "{{"+use.Name+"}}")
	}
	c.leftOut = append(c.leftOut, LeftOut{[]*source.Line{l.Line}, "nothing replaces " + strings.Join(names, " and ")})
}
