// Package syntax reads what the texts of a process source and of an adapter have in common: words,
// placeholders, and the names in them.
package syntax

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// A word names a role, a tag, a section, a process or one part of a dotted name.
const word = `[a-z][a-z0-9_-]*`

var (
	// IsWord reports whether s is a word.
	IsWord = regexp.MustCompile(`^` + word + `$`).MatchString
	// IsDotted reports whether s is one or more words joined by dots.
	IsDotted = regexp.MustCompile(`^` + word + `(\.` + word + `)*$`).MatchString
	// IsVersion reports whether s is a semantic version without build metadata.
	IsVersion = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`).MatchString
)

// CheckPlain rejects what cannot stand in a text that goes into the output as it is: a line break
// would move other text, and a placeholder would reach the reader unresolved.
func CheckPlain(s string) error {
	if strings.ContainsAny(s, "\r\n") {
		return errors.New("contains a line break")
	}
	if strings.ContainsFunc(s, unicode.IsControl) {
		return errors.New("contains a control character")
	}
	if s != "" && strings.TrimSpace(s) == "" {
		return errors.New("is blank")
	}
	if strings.Contains(s, "{{") {
		return errors.New("contains {{, but nothing is substituted here")
	}
	return nil
}

// Misleads reports whether a character can hide text from a reader or turn it around, on a terminal or
// in an editor. A tab and a line feed do not.
func Misleads(r rune) bool {
	return r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r))
}

// Quote writes a text without control characters as a string that JSON, YAML and TOML read alike.
func Quote(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(s); err != nil {
		panic(err) // A string can always be encoded.
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Token is a part of a placeholder or a directive: a bare word, a quoted text, or key=value.
type Token struct {
	Key    string // empty for a word or a text on its own
	Value  string
	Quoted bool
}

func isBare(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
		c == '.' || c == '_' || c == '/' || c == '-'
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

// Tokenize splits s, which starts after the opening mark, up to the closing mark. It returns the
// tokens and how much of s they take, including the closing mark.
func Tokenize(s, closing string) ([]Token, int, error) {
	var tokens []Token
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
			tokens = append(tokens, Token{Value: text, Quoted: true})
			continue
		}
		name := bare()
		if name == "" {
			return nil, 0, fmt.Errorf("unexpected %s", excerpt(s[i:]))
		}
		if i == len(s) || s[i] != '=' {
			tokens = append(tokens, Token{Value: name})
			continue
		}
		i++
		if i < len(s) && s[i] == '"' {
			text, n, err := unquote(s[i:])
			if err != nil {
				return nil, 0, err
			}
			i += n
			tokens = append(tokens, Token{Key: name, Value: text, Quoted: true})
			continue
		}
		value := bare()
		if value == "" {
			return nil, 0, fmt.Errorf("%s= has no value; blanks are not allowed around = and other characters need quotes", name)
		}
		tokens = append(tokens, Token{Key: name, Value: value})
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
