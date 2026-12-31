package compile

import (
	"regexp"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/syntax"
)

var (
	start       = regexp.MustCompile(`^ *(([-*+]|[0-9]+[.)]|#{1,6}( [0-9]+\.)?) +)?$`)
	bareMarker  = regexp.MustCompile(`^ *([-*+]|[0-9]+[.)])$`)
	bareHeading = regexp.MustCompile(`^#{1,6}( [0-9]+\.)?$`)
)

// What a line starts with if it is more than a line of text.
var (
	fenceLine = regexp.MustCompile("^[ \t]*(```|~~~)")
	structure = regexp.MustCompile(`^[ \t]*(#{1,6}[ \t]|[-*+][ \t]|[0-9]+[.)][ \t]|>|<!--)`)
)

// outLine is a line of the output.
type outLine struct {
	text  string
	pos   diag.Pos     // of the line in the source
	added bool         // it comes from an overlay
	part  *source.Node // of the overlay
	from  *line        // nil for a blank line outside of code
}

func join(lines []outLine) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.text)
		b.WriteByte('\n')
	}
	return b.String()
}

// substitute replaces the placeholders and makes one blank line of several. A part of an overlay always
// has a blank line before and after it. If nothing is left of it, it leaves none behind.
func (c *compiler) substitute(lines []*line) []outLine {
	var out []outLine
	blank := false // a blank line is due before the next text
	for _, l := range lines {
		text, keep := c.replace(l)
		sameAsLast := len(out) > 0 && out[len(out)-1].part == l.part
		switch {
		case !keep:
			c.leaveOutLine(l)
		case !l.Fenced && strings.TrimSpace(text) == "":
			blank = blank || sameAsLast
			if !l.Blank() {
				c.leaveOutLine(l)
			}
		default:
			if len(out) > 0 && (blank || !sameAsLast) {
				between := outLine{pos: l.Pos}
				if sameAsLast {
					between.added, between.part = l.Added, l.part
				}
				out = append(out, between)
			}
			blank = false
			out = append(out, outLine{text, l.Pos, l.Added, l.part, l})
		}
	}
	return out
}

// replace returns the final text of a line; false if the line goes away.
func (c *compiler) replace(l *line) (string, bool) {
	indent := strings.Repeat(" ", l.indent)
	if len(l.Parts) == 1 {
		return indent + l.lead, true
	}
	var b strings.Builder
	b.WriteString(l.lead)
	gone := strings.TrimSpace(l.lead) == "" // whether the line held only placeholders that became nothing
	eatBlank := false                       // whether the next text loses the space it starts with
	for _, part := range l.Parts[1:] {
		if part.Placeholder == nil {
			text := part.Text
			if eatBlank {
				text = strings.TrimPrefix(text, " ")
			}
			eatBlank = false
			b.WriteString(text)
			gone = gone && strings.TrimSpace(text) == ""
			continue
		}
		value := c.checked(l, part.Placeholder)
		if value != "" {
			b.WriteString(value)
			gone, eatBlank = false, false
			continue
		}
		// Nothing takes one space along, so that none is left over. At the start of the text that is
		// the space after it, because the one before belongs to the indentation or the marker.
		if before := b.String(); start.MatchString(before) {
			eatBlank = true
		} else if shorter, ok := strings.CutSuffix(before, " "); ok {
			b.Reset()
			b.WriteString(shorter)
		}
	}
	if gone {
		return "", false
	}
	text := strings.TrimRight(b.String(), " \t")
	if raw := l.Raw(); fenceLine.MatchString(text) && !fenceLine.MatchString(raw) ||
		!l.Fenced && structure.MatchString(text) && !structure.MatchString(raw) {
		c.problems.Add(l.Pos, "the text that is substituted at the start of this line would begin or end a heading, a list item, a quote, a code block or a comment")
	}
	if !l.Fenced {
		if bareMarker.MatchString(text) {
			c.problems.Add(l.Pos, "nothing is left of this list item but its marker; put it in an optional-if-unbound block or give an else text")
		}
		if bareHeading.MatchString(text) {
			c.problems.Add(l.Pos, "nothing is left of this heading; put it in an optional-if-unbound block or give an else text")
		}
	}
	return indent + text, true
}

// checked returns the value of a placeholder, or "" after reporting a problem.
func (c *compiler) checked(l *line, ph *syntax.Placeholder) string {
	value, bound, err := c.value(ph)
	l.uses = append(l.uses, Use{ph, bound})
	switch {
	case err != nil:
		c.problems.Add(l.Pos, "{{%s}}: %s", ph.Name, err)
	case strings.ContainsAny(value, "\r\n"):
		c.problems.Add(l.Pos, "{{%s}}: the text for it contains a line break", ph.Name)
	case !l.Fenced && strings.HasPrefix(strings.TrimSpace(l.Raw()), "|") && strings.Contains(value, "|"):
		c.problems.Add(l.Pos, "{{%s}}: the text for it contains |, which would add a cell to this table", ph.Name)
	default:
		return value
	}
	return "?" // not nothing, which could cause a second complaint about the same line
}
