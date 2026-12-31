package source

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
)

// Line is one line of the joined text.
type Line struct {
	Pos    diag.Pos
	Fenced bool // part of a fenced code block, including the fences
	Opens  bool // the line that opens a fenced code block
	Added  bool // the line comes from an overlay

	// Parts is the text of the line. The first part is always literal, though maybe empty.
	Parts []syntax.Part

	raw string
}

// Blank reports whether the line has no text, as written in the source.
func (l *Line) Blank() bool { return strings.TrimSpace(l.raw) == "" }

// Raw is the line as written in the source.
func (l *Line) Raw() string { return l.raw }

func blankLine(pos diag.Pos) *Line { return &Line{Pos: pos, Parts: []syntax.Part{{}}} }

var (
	lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

	fence           = regexp.MustCompile("^[ \t]*(`{3,}|~{3,})(.*)$")
	fenceAfterItem  = regexp.MustCompile("^[ \t]*([-*+]|[0-9]+[.)])[ \t]+(`{3,}[^`]*|~{3,}.*)$")
	heading         = regexp.MustCompile(`^(#{1,6})([ \t]|$)`)
	indentedHeading = regexp.MustCompile(`^ {1,3}#{1,6}([ \t]|$)`)
)

// Level returns the level of a heading, or 0 if the line is not one.
func (l *Line) Level() int {
	if l.Fenced {
		return 0
	}
	if m := heading.FindStringSubmatch(l.raw); m != nil {
		return len(m[1])
	}
	return 0
}

// scan splits a file into lines and finds fenced code and placeholders.
func scan(file string, data []byte, problems *diag.List) []*Line {
	if !utf8.Valid(data) {
		problems.Add(diag.Pos{File: file}, "the file is not UTF-8")
		return nil
	}
	text := lineEnds.Replace(strings.TrimPrefix(string(data), "\ufeff"))
	var lines []*Line
	var open string // the marks that opened the current code block
	var openPos diag.Pos
	for i, raw := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		l := &Line{Pos: diag.Pos{File: file, Line: i + 1}, raw: raw}
		lines = append(lines, l)

		m := fence.FindStringSubmatch(raw)
		switch {
		case open != "":
			l.Fenced = true
			if m != nil && strings.HasPrefix(m[1], open) && strings.Trim(m[2], " \t") == "" {
				open = ""
			}
		case m != nil && !(m[1][0] == '`' && strings.Contains(m[2], "`")):
			l.Fenced, l.Opens = true, true
			open, openPos = m[1], l.Pos
		}

		if !l.Fenced || l.Opens {
			checkLayout(l, problems)
		}
		if directiveStart.MatchString(raw) && !l.Fenced {
			continue // the directive is read when the blocks are
		}
		parts, err := syntax.Parse(raw)
		if err != nil {
			problems.Add(l.Pos, "%s", err)
		}
		l.Parts = parts
	}
	if open != "" {
		problems.Add(openPos, "the code block that starts here is not closed in this file")
	}
	return lines
}

// checkLayout rejects lines that a code host shows differently from how they are read here.
func checkLayout(l *Line, problems *diag.List) {
	indent := l.raw[:len(l.raw)-len(strings.TrimLeft(l.raw, " \t"))]
	switch {
	case l.Blank():
	case strings.Contains(indent, "\t"):
		problems.Add(l.Pos, "the line is indented with a tab; use spaces outside code blocks")
	case indentedHeading.MatchString(l.raw):
		problems.Add(l.Pos, "a heading has to start at the beginning of its line")
	case fenceAfterItem.MatchString(l.raw):
		problems.Add(l.Pos, "a code block in a list item has to start on its own line")
	}
}
