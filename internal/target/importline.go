package target

import (
	"regexp"
	"strings"
)

var (
	fence     = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	heading   = regexp.MustCompile(`^ {0,3}#{1,6}([ \t]|$)`)
	blankRun  = regexp.MustCompile(`\n[ \t]*\n`)
	comment   = regexp.MustCompile(`(?s)<!--.*?-->`)
	htmlBlock = regexp.MustCompile(`^ {0,3}<([A-Za-z/!?][A-Za-z0-9-]*)`)
)

// hasImport reports whether a CLAUDE.md imports the file. Claude Code ignores an import in code and
// removes comments, so neither counts. Nor does one in a block of HTML, where Markdown is not read.
// In doubt the answer is no: a line too many in CLAUDE.md does no harm, and an import that does
// nothing would go unnoticed.
func hasImport(text, file string) bool {
	text = strings.TrimPrefix(normalize(text), mark)
	for _, paragraph := range blankRun.Split(withoutBlocks(text), -1) {
		for _, word := range strings.Fields(comment.ReplaceAllString(withoutCodeSpans(paragraph), " ")) {
			if word == "@"+file || word == "@./"+file {
				return true
			}
		}
	}
	return false
}

// withoutBlocks removes fenced and indented code and blocks of HTML, which include comments.
func withoutBlocks(text string) string {
	var kept []string
	open := ""        // the fence of the code block we are in
	until := ""       // what ends the HTML block we are in; a blank line if it is only a blank
	mayIndent := true // an indented line here starts or continues a code block
	for _, line := range strings.Split(text, "\n") {
		m := fence.FindStringSubmatch(line)
		blank := strings.TrimSpace(line) == ""
		if open == "" && until == "" {
			until = htmlEnd(line)
		}
		switch {
		case open != "":
			if m != nil && strings.HasPrefix(m[1], open) && strings.Trim(m[2], " \t") == "" {
				open = ""
			}
			mayIndent = true
			line = ""
		case until != "":
			if until == " " && blank || until != " " && strings.Contains(strings.ToLower(line), until) {
				until = ""
			}
			mayIndent = true
			line = ""
		case m != nil && !(m[1][0] == '`' && strings.Contains(m[2], "`")):
			open, line = m[1], ""
		case blank:
			mayIndent = true
		case mayIndent && (strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t")):
			line = ""
		default:
			mayIndent = heading.MatchString(line)
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// htmlEnd returns what ends the block of HTML that the line starts, or nothing if it starts none.
func htmlEnd(line string) string {
	m := htmlBlock.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	switch tag := strings.ToLower(m[1]); tag {
	case "pre", "script", "style", "textarea":
		return "</" + tag
	}
	if strings.HasPrefix(strings.TrimSpace(line), "<!--") {
		return "-->"
	}
	return " "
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
