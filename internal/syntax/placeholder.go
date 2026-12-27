package syntax

import (
	"fmt"
	"strings"
)

// Kind says what a placeholder stands for.
type Kind int

// The kinds of placeholders.
const (
	Call       Kind = iota // how to use a capability
	GroupName              // the display name of a group's tool
	Note                   // a note about a capability or a group
	Role                   // the wording for a role
	Param                  // a parameter of the process or of the adapter
	SectionRef             // the number of a section
	Argument               // an argument of the call in an adapter
)

// Part is literal text or a placeholder.
type Part struct {
	Text        string
	Placeholder *Placeholder
}

// Placeholder is a {{…}}. Parse sets everything but Kind, Target and Key.
type Placeholder struct {
	Kind   Kind
	Name   string            // as written, such as "tracker.set_state.note.merge_guard"
	Target string            // the capability, group, role, parameter, section or argument it is about
	Key    string            // the key of a note
	Args   map[string]string // the arguments of a call
	Else   *string           // the text for the case that there is nothing to substitute
}

// Parse splits a line into literal text and placeholders. The first part is always literal, though
// maybe empty. After a defect the rest of the line is taken as text.
func Parse(s string) ([]Part, error) {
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
			return parts, nil
		}
		if i > 0 && s[i-1] == '\\' {
			text(s[:i-1] + "{{")
			s = s[i+2:]
			continue
		}
		text(s[:i])
		tokens, n, err := Tokenize(s[i+2:], "}}")
		var p *Placeholder
		if err == nil {
			p, err = newPlaceholder(tokens)
		}
		if err != nil {
			text(s[i:])
			return parts, fmt.Errorf(`placeholder %s: %w (write \{{ for a literal {{)`, excerpt(s[i:]), err)
		}
		parts = append(parts, Part{Placeholder: p})
		s = s[i+2+n:]
	}
}

func newPlaceholder(tokens []Token) (*Placeholder, error) {
	if len(tokens) == 0 {
		return nil, fmt.Errorf("the name is missing")
	}
	first := tokens[0]
	if first.Key != "" || first.Quoted || !IsDotted(first.Value) {
		return nil, fmt.Errorf("it has to start with a name of lower-case words joined by dots")
	}
	p := &Placeholder{Name: first.Value, Args: map[string]string{}}
	rest := tokens[1:]
	for i, t := range rest {
		switch {
		case t.Key != "":
			if _, ok := p.Args[t.Key]; ok {
				return nil, fmt.Errorf("%s is given twice", t.Key)
			}
			if t.Value == "" {
				return nil, fmt.Errorf("%s is empty", t.Key)
			}
			p.Args[t.Key] = t.Value
		case t.Value == "else" && !t.Quoted:
			if i+2 != len(rest) || rest[i+1].Key != "" || !rest[i+1].Quoted {
				return nil, fmt.Errorf("else must be followed by one quoted text and nothing more")
			}
			p.Else = &rest[i+1].Value
			return p, nil
		default:
			return nil, fmt.Errorf("%q is neither key=value nor else", t.Value)
		}
	}
	return p, nil
}
