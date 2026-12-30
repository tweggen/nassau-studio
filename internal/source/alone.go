package source

import (
	"regexp"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
)

// checkAlone tests a part of an overlay as it is written, with a word in the place of each placeholder.
// Compiling tests the result again, because there other text can stand next to each other.
func (n *Node) checkAlone(problems *diag.List) {
	var texts []string
	var places []diag.Pos
	n.walk(func(n *Node) {
		if n.Kind != Text {
			return
		}
		var b strings.Builder
		for _, part := range n.Line.Parts {
			if b.WriteString(part.Text); part.Placeholder != nil {
				b.WriteString("x")
			}
		}
		texts, places = append(texts, b.String()), append(places, n.Pos)
	})
	StandsAlone(texts, n.Kind == Section, func(i int, defect string) { problems.Add(places[i], "%s", defect) })
}

var (
	marker     = regexp.MustCompile(`^([-*+]|([0-9]{1,9})[.)])( +|$)`)
	underline  = regexp.MustCompile(`^(=+|-+)[ \t]*$`)
	topHeading = regexp.MustCompile(`^#{1,2}([ \t]|$)`)
	delimiters = regexp.MustCompile(`^[ \t>|:-]*-[ \t>|:-]*$`) // what the second line of a table looks like
	autolink   = regexp.MustCompile(`^<[A-Za-z][A-Za-z0-9+.-]+:[^\s<>]*>`)
	bareLink   = regexp.MustCompile(`^(?i:://|www\.)`) // ends at a blank or a <
	html       = regexp.MustCompile(`^<[A-Za-z/!?]`)
	escaped    = regexp.MustCompile("\\\\[!-/:-@\\[-`{-~]")
)

// StandsAlone reports what in a part of an overlay can change how the text around it is shown: text that
// belongs to the item before it, a comment, HTML or a code block that goes on after it, a link target,
// and a heading that ends the section. If section is set, the first line is the heading of the part.
//
// It reads the text as a code host does. Where it is not sure how one does, it reports the line: a
// writer can always say it in another way, but nobody would notice a rule that is not shown any more.
func StandsAlone(lines []string, section bool, report func(i int, defect string)) {
	open, openAt, openIndent := "", 0, 0 // the marks of the current code block, and where it starts
	var items []int                      // the columns where the text of the open list items starts
	above, aboveItems := "", 0           // the line directly above, or nothing, and how many items it is in
	table := false
	begun := false
	for i, line := range lines {
		bad := func(defect string) { report(i, defect) }
		if strings.ContainsFunc(line, syntax.Misleads) {
			bad("the line has a control character, or one that turns the direction of the text around")
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		text := strings.TrimRight(line[indent:], " \t")
		marks := fence.FindStringSubmatch(line)

		if open != "" {
			closes := marks != nil && strings.HasPrefix(marks[1], open) && strings.Trim(marks[2], " \t") == ""
			if text != "" && indent < openIndent || closes && (indent != openIndent || text[0] == '\t') {
				bad("in an overlay, no line of a code block can be indented less than its first one, and the last one has to be indented like it")
			}
			if closes {
				open, above, aboveItems = "", line, len(items)
			}
			continue
		}
		if text == "" {
			above, table = "", false
			continue
		}
		if !begun && indent > 0 {
			bad("a part of an overlay has to start at the left margin, or it belongs to the item before it")
		}
		begun = true
		if strings.Contains(text, "\t") {
			bad("in an overlay, a tab can only stand in a code block; use spaces")
		}

		for len(items) > 0 && items[len(items)-1] > indent {
			items = items[:len(items)-1]
		}
		column := 0
		if len(items) > 0 {
			column = items[len(items)-1]
		}
		if marks != nil && !(marks[1][0] == '`' && strings.Contains(marks[2], "`")) {
			if indent-column > 3 {
				bad("this line is indented too far to start a code block, so a code host shows it and what follows as text")
			}
			open, openAt, openIndent = marks[1], i, indent
			continue
		}

		text, items = withoutMarkers(text, indent, items, indent-column <= 3, above != "" && aboveItems == len(items))
		if topHeading.MatchString(text) && !(section && i == 0) {
			bad("an overlay can have a heading of level 1 or 2 only as the first line of a section of its own")
		}
		if above != "" && underline.MatchString(text) {
			bad("this line makes a heading of the one above it; put a blank line between them")
		}
		if definesLink(text) {
			bad("an overlay cannot define a link target, because it would hold for the whole file; write the target into the link")
		}
		table = table || delimiters.MatchString(line) || i+1 < len(lines) && delimiters.MatchString(lines[i+1])
		cells := []string{text}
		if table { // perhaps: a line between paragraphs looks like one, so the whole line counts too
			cells = append(cells, splitCells(text)...)
		}
		for _, cell := range cells {
			if defect := inlineDefect(cell); defect != "" {
				bad(defect)
				break
			}
		}
		above, aboveItems = line, len(items)
	}
	if open != "" {
		report(openAt, "the code block that starts here is not closed in this part of the overlay")
	}
}

// withoutMarkers takes the marks of list items and quotes from the start of a line, and adds the items to
// those that are open. If certain is not set, the line can be code or go on with the paragraph above, so
// its marks may start no item.
func withoutMarkers(text string, column int, items []int, certain, inParagraph bool) (string, []int) {
	items = slices.Clip(items)
	for {
		if rest, ok := strings.CutPrefix(text, ">"); ok {
			certain = false // a line without the mark of the quote does not belong to an item in it
			text = strings.TrimLeft(rest, " \t")
			continue
		}
		m := marker.FindStringSubmatch(text)
		if m == nil {
			return text, items
		}
		rest := text[len(m[0]):]
		if inParagraph && (rest == "" || m[2] != "" && strings.TrimLeft(m[2], "0") != "1") {
			certain = false // only an item with text and the number 1 can interrupt a paragraph
		}
		blanks := len(m[3])
		if blanks > 4 || rest == "" {
			blanks = 1 // the rest is code, or the text starts on the next line
		}
		column += len(m[1]) + blanks
		if certain {
			items = append(items, column)
		}
		if rest == "" {
			return text, items // a - alone can also make a heading of the line above
		}
		text, inParagraph = rest, false
	}
}

// definesLink reports whether a line can define a link target. The name before it can start on an
// earlier line.
func definesLink(text string) bool {
	text = escaped.ReplaceAllString(text, "")
	before, _, ok := strings.Cut(text, "]:")
	return ok && (strings.HasPrefix(text, "[") || !strings.Contains(before, "["))
}

// splitCells splits a row of a table. A code span does not protect a |, only a backslash does.
func splitCells(text string) []string {
	var cells []string
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '|':
			cells = append(cells, text[start:i])
			start = i + 1
		}
	}
	return append(cells, text[start:])
}

// inlineDefect finds HTML outside of code. Each code span has to end on its line, because otherwise the
// lines around decide what is code.
func inlineDefect(text string) string {
	for i := 0; i < len(text); {
		if bareLink.MatchString(text[i:]) {
			end := i + strings.IndexAny(text[i:]+" ", " \t<")
			if !strings.ContainsAny(text[i:end], "`\\") {
				i = end
				continue
			}
			// A code host takes these characters into the link.
			return "in an overlay, a link has to end before a ` or a \\; put a blank between them, or the link between < and >"
		}
		switch text[i] {
		case '\\':
			i += 2
		case '`':
			n := len(text[i:]) - len(strings.TrimLeft(text[i:], "`"))
			i += n
			end := closing(text[i:], n)
			if end < 0 {
				return "in an overlay, a code span has to end on the line, and in the cell of a table, where it starts; write \\` for a backtick that starts none"
			}
			i += end + n
		case '<':
			if link := autolink.FindString(text[i:]); link != "" {
				i += len(link)
			} else if html.MatchString(text[i:]) {
				return "an overlay cannot have HTML or a comment outside of code; write \\< for a < that is only text"
			} else {
				i++
			}
		default:
			i++
		}
	}
	return ""
}

// closing returns where the next run of exactly n backticks starts, or -1.
func closing(text string, n int) int {
	for i := 0; i < len(text); {
		if text[i] != '`' {
			i++
			continue
		}
		run := len(text[i:]) - len(strings.TrimLeft(text[i:], "`"))
		if run == n {
			return i
		}
		i += run
	}
	return -1
}
