package source

import (
	"fmt"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
)

// Kind says what a placeholder stands for.
type Kind int

// The kinds of placeholders.
const (
	Call      Kind = iota // how to use a capability
	GroupName             // the display name of a group's tool
	Note                  // a note about a capability or a group
	Role                  // the wording for a role
	ParamRef              // a parameter of the process
	SectionRef
)

// Placeholder is a {{…}} of the source.
type Placeholder struct {
	Kind   Kind
	Name   string            // as written, such as "tracker.set_state.note.merge_guard"
	Target string            // the capability, group, role, parameter or section it is about
	Key    string            // the key of a note
	Args   map[string]string // the arguments of a call
	Else   *string           // the text for the case that there is nothing to substitute
}

// parseText splits a line into literal text and placeholders. After a defect the rest of the line
// is taken as text.
func parseText(pos diag.Pos, s string, problems *diag.List) []Part {
	parts := []Part{{}}
	text := func(t string) {
		if last := &parts[len(parts)-1]; last.Placeholder == nil {
			last.Text += t
		} else if t != "" {
			parts = append(parts, Part{Text: t})
		}
	}
	for {
		i := strings.Index(s, "{{")
		if i < 0 {
			text(s)
			return parts
		}
		if i > 0 && s[i-1] == '\\' {
			text(s[:i-1] + "{{")
			s = s[i+2:]
			continue
		}
		text(s[:i])
		tokens, n, err := tokenize(s[i+2:], "}}")
		var p *Placeholder
		if err == nil {
			p, err = newPlaceholder(tokens)
		}
		if err != nil {
			problems.Add(pos, `placeholder %s: %s (write \{{ for a literal {{)`, excerpt(s[i:]), err)
			text(s[i:])
			return parts
		}
		parts = append(parts, Part{Placeholder: p})
		s = s[i+2+n:]
	}
}

func newPlaceholder(tokens []token) (*Placeholder, error) {
	if len(tokens) == 0 {
		return nil, fmt.Errorf("the name is missing")
	}
	first := tokens[0]
	if first.key != "" || first.quoted || !isDotted(first.value) {
		return nil, fmt.Errorf("it has to start with a name of lower-case words joined by dots")
	}
	p := &Placeholder{Name: first.value, Args: map[string]string{}}
	rest := tokens[1:]
	for i, t := range rest {
		switch {
		case t.key != "":
			if _, ok := p.Args[t.key]; ok {
				return nil, fmt.Errorf("%s is given twice", t.key)
			}
			if t.value == "" {
				return nil, fmt.Errorf("%s is empty", t.key)
			}
			p.Args[t.key] = t.value
		case t.value == "else" && !t.quoted:
			if i+2 != len(rest) || rest[i+1].key != "" || !rest[i+1].quoted {
				return nil, fmt.Errorf("else must be followed by one quoted text and nothing more")
			}
			p.Else = &rest[i+1].value
			return p, nil
		default:
			return nil, fmt.Errorf("%q is neither key=value nor else", t.value)
		}
	}
	return p, nil
}
