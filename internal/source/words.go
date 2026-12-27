package source

import (
	"fmt"
	"regexp"
	"strings"
)

// A word names a role, a tag, a section, a process or one part of a dotted name.
const word = `[a-z][a-z0-9_-]*`

var (
	isWord   = regexp.MustCompile(`^` + word + `$`).MatchString
	isDotted = regexp.MustCompile(`^` + word + `(\.` + word + `)*$`).MatchString
)

// A token of a placeholder or a directive: a bare word, a quoted text, or key=value.
type token struct {
	key    string // empty for a word or a text on its own
	value  string
	quoted bool
}

func isBare(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
		c == '.' || c == '_' || c == '/' || c == '-'
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

// tokenize splits s, which starts after the opening mark, up to the closing mark. It returns the
// tokens and how much of s they take, including the closing mark.
func tokenize(s, closing string) ([]token, int, error) {
	var tokens []token
	i := 0
	bare := func() string {
		start := i
		for i < len(s) && isBare(s[i]) && !strings.HasPrefix(s[i:], closing) {
			i++
		}
		return s[start:i]
	}
	for separated := true; ; {
		for i < len(s) && isBlank(s[i]) {
			i++
			separated = true
		}
		switch {
		case i == len(s):
			return nil, 0, fmt.Errorf("%s is missing on this line", closing)
		case strings.HasPrefix(s[i:], closing):
			return tokens, i + len(closing), nil
		case !separated:
			return nil, 0, fmt.Errorf("a blank is missing before %s", excerpt(s[i:]))
		}
		separated = false

		if s[i] == '"' {
			text, n, err := unquote(s[i:])
			if err != nil {
				return nil, 0, err
			}
			i += n
			tokens = append(tokens, token{value: text, quoted: true})
			continue
		}
		name := bare()
		if name == "" {
			return nil, 0, fmt.Errorf("unexpected %s", excerpt(s[i:]))
		}
		if i == len(s) || s[i] != '=' {
			tokens = append(tokens, token{value: name})
			continue
		}
		i++
		if i < len(s) && s[i] == '"' {
			text, n, err := unquote(s[i:])
			if err != nil {
				return nil, 0, err
			}
			i += n
			tokens = append(tokens, token{key: name, value: text, quoted: true})
			continue
		}
		value := bare()
		if value == "" {
			return nil, 0, fmt.Errorf("%s= has no value; blanks are not allowed around = and other characters need quotes", name)
		}
		tokens = append(tokens, token{key: name, value: value})
	}
}

// unquote reads the quoted text that s starts with and returns it with its length in s.
func unquote(s string) (string, int, error) {
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '"':
			// Nothing inside a quoted text is substituted, so this would reach the reader as it is.
			if strings.Contains(b.String(), "{{") {
				return "", 0, fmt.Errorf("a quoted text cannot contain {{")
			}
			return b.String(), i + 1, nil
		case '\\':
			if i++; i == len(s) || s[i] != '"' && s[i] != '\\' {
				return "", 0, fmt.Errorf(`inside quotes, \ can only stand before " or \`)
			}
		}
		b.WriteByte(s[i])
	}
	return "", 0, fmt.Errorf("a quote is not closed on this line")
}

func excerpt(s string) string {
	r := []rune(s)
	if len(r) > 12 {
		return fmt.Sprintf("%q", string(r[:12])+"…")
	}
	return fmt.Sprintf("%q", s)
}
