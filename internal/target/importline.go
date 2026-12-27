package target

import (
	"regexp"
	"strings"
)

var (
	fence     = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	blankRun  = regexp.MustCompile(`\n[ \t]*\n`)
	htmlNotes = regexp.MustCompile(`(?s)<!--.*?(-->|$)`)
)

// hasImport reports whether a CLAUDE.md imports the file. Claude Code ignores an import in code and
// removes comments, so neither counts. In doubt the answer is no: a line too many in CLAUDE.md does
// no harm, and an import that does nothing would go unnoticed.
func hasImport(text, file string) bool {
	text = strings.TrimPrefix(normalize(text), mark)
	for _, paragraph := range blankRun.Split(withoutCodeBlocks(text), -1) {
		for _, word := range strings.Fields(withoutCodeSpans(paragraph)) {
			if word == "@"+file || word == "@./"+file {
				return true
			}
		}
	}
	return false
}

// withoutCodeBlocks removes fenced and indented code, and then comments, which can contain blank lines.
func withoutCodeBlocks(text string) string {
	var kept []string
	open := ""        // the fence of the block we are in
	mayIndent := true // an indented line here starts or continues a code block
	for _, line := range strings.Split(text, "\n") {
		m := fence.FindStringSubmatch(line)
		switch {
		case open != "":
			if m != nil && strings.HasPrefix(m[1], open) && strings.TrimSpace(m[2]) == "" {
				open = ""
			}
			mayIndent = true
			line = ""
		case m != nil && !(m[1][0] == '`' && strings.Contains(m[2], "`")):
			open, line = m[1], ""
		case strings.TrimSpace(line) == "":
			mayIndent = true
		case mayIndent && (strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t")):
			line = ""
		default:
			mayIndent = false
		}
		kept = append(kept, line)
	}
	return htmlNotes.ReplaceAllString(strings.Join(kept, "\n"), " ")
}

// withoutCodeSpans removes what stands between two runs of equally many backticks.
func withoutCodeSpans(s string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '`')
		if i < 0 {
			return b.String() + s
		}
		n := len(s[i:]) - len(strings.TrimLeft(s[i:], "`"))
		b.WriteString(s[:i])
		run := s[i : i+n]
		s = s[i+n:]
		if end := closing(s, n); end >= 0 {
			b.WriteString("`") // keeps the words around it apart from each other and from an @
			s = s[end+n:]
		} else {
			b.WriteString(run)
		}
	}
}

// closing returns where the next run of exactly n backticks starts, or -1.
func closing(s string, n int) int {
	for at := 0; ; {
		i := strings.IndexByte(s[at:], '`')
		if i < 0 {
			return -1
		}
		at += i
		length := len(s[at:]) - len(strings.TrimLeft(s[at:], "`"))
		if length == n {
			return at
		}
		at += length
	}
}
