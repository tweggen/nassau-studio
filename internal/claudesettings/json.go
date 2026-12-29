package claudesettings

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
)

// maxDepth is far more than any settings need. It limits the stack, and the white space that the
// indentation takes.
const maxDepth = 100

// value is a JSON value with its text, so that it can be written as it was.
type value struct {
	kind    jsontext.Kind // '{', '[', '"', '0', 't', 'f' or 'n'
	text    string        // as it is written; empty for an object and a list
	members []member      // of an object
	items   []*value      // of a list
	line    int
}

type member struct {
	name string // without escapes
	text string // as it is written
	*value
}

// get returns the member of an object, or nil if it has none with this name.
func (v *value) get(name string) *value {
	for _, m := range v.members {
		if m.name == name {
			return m.value
		}
	}
	return nil
}

// str returns the text that a string stands for, or nothing if the value is no string.
func (v *value) str() string {
	if v == nil || v.kind != '"' {
		return ""
	}
	s, err := jsontext.AppendUnquote(nil, v.text)
	if err != nil {
		panic(err) // The parser has accepted it.
	}
	return string(s)
}

func bad(line int, format string, args ...any) error {
	return diag.Problems{{Pos: diag.Pos{File: Path, Line: line}, Message: fmt.Sprintf(format, args...)}}
}

// parse reads strict JSON. A key that stands twice in an object is an error, because programs do not
// agree which one counts.
func parse(text string) (*value, error) {
	if strings.HasPrefix(text, "\ufeff") {
		return nil, bad(1, "starts with a byte order mark, which is not valid in JSON")
	}
	p := parser{text: text, decoder: jsontext.NewDecoder(strings.NewReader(text)), line: 1}
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	if _, err := p.decoder.ReadToken(); err != io.EOF {
		return nil, bad(p.lineAt(p.decoder.InputOffset()), "has something after the end of the JSON value")
	}
	return v, nil
}

type parser struct {
	text    string
	decoder *jsontext.Decoder

	// How far lines are counted.
	at   int
	line int
}

// lineAt returns the line of what comes next after an offset. Offsets have to grow from call to call.
func (p *parser) lineAt(offset int64) int {
	to := int(offset)
	for to < len(p.text) && strings.IndexByte(" \t\r\n:,", p.text[to]) >= 0 {
		to++
	}
	if to > p.at {
		p.line += strings.Count(p.text[p.at:to], "\n")
		p.at = to
	}
	return p.line
}

func (p *parser) explain(err error) error {
	var defect *jsontext.SyntacticError
	switch {
	case err == io.EOF:
		return bad(0, "is empty; it needs at least {}")
	case !errors.As(err, &defect):
		return bad(0, "is not valid JSON: %v", err)
	}
	line := 1 + strings.Count(p.text[:min(int(defect.ByteOffset), len(p.text))], "\n")
	if errors.Is(err, jsontext.ErrDuplicateName) {
		return bad(line, "has the key %q twice in the same object", defect.JSONPointer.LastToken())
	}
	return bad(line, "is not valid JSON: %v", defect.Err)
}

func (p *parser) value() (*value, error) {
	line := p.lineAt(p.decoder.InputOffset())
	kind := p.decoder.PeekKind()
	if kind != '{' && kind != '[' {
		raw, err := p.decoder.ReadValue()
		if err != nil {
			return nil, p.explain(err)
		}
		return &value{kind: kind, text: string(raw), line: line}, nil
	}
	if p.decoder.StackDepth() >= maxDepth {
		return nil, bad(line, "has more than %d objects and lists inside each other", maxDepth)
	}
	if _, err := p.decoder.ReadToken(); err != nil {
		return nil, p.explain(err)
	}
	v := &value{kind: kind, line: line}
	for {
		switch next := p.decoder.PeekKind(); {
		case next == '}' || next == ']':
			if _, err := p.decoder.ReadToken(); err != nil { // the wrong one of the two
				return nil, p.explain(err)
			}
			return v, nil
		case kind == '[':
			item, err := p.value()
			if err != nil {
				return nil, err
			}
			v.items = append(v.items, item)
		default:
			name, err := p.value() // the decoder accepts only a string here, and only one that is new
			if err != nil {
				return nil, err
			}
			content, err := p.value()
			if err != nil {
				return nil, err
			}
			v.members = append(v.members, member{name.str(), name.text, content})
		}
	}
}

// write appends the value with an indentation of two spaces.
func (v *value) write(b *strings.Builder, indent string) {
	inner := indent + "  "
	switch {
	case v.kind == '{' && len(v.members) > 0:
		for i, m := range v.members {
			b.WriteString(separator(i, "{") + inner + m.text + ": ")
			m.write(b, inner)
		}
		b.WriteString("\n" + indent + "}")
	case v.kind == '[' && len(v.items) > 0:
		for i, item := range v.items {
			b.WriteString(separator(i, "[") + inner)
			item.write(b, inner)
		}
		b.WriteString("\n" + indent + "]")
	case v.kind == '{':
		b.WriteString("{}")
	case v.kind == '[':
		b.WriteString("[]")
	default:
		b.WriteString(v.text)
	}
}

func separator(i int, open string) string {
	if i == 0 {
		return open + "\n"
	}
	return ",\n"
}

// equal compares by value: the order of keys and the spelling of numbers and escapes do not count.
func (v *value) equal(w *value) bool {
	if w == nil || v.kind != w.kind || len(v.members) != len(w.members) || len(v.items) != len(w.items) {
		return false
	}
	for _, m := range v.members {
		if !m.equal(w.get(m.name)) {
			return false
		}
	}
	for i, item := range v.items {
		if !item.equal(w.items[i]) {
			return false
		}
	}
	switch v.kind {
	case '"':
		return v.str() == w.str()
	case '0':
		// Claude Code reads a number as a float64 too.
		a, errA := strconv.ParseFloat(v.text, 64)
		b, errB := strconv.ParseFloat(w.text, 64)
		return errA == nil && errB == nil && a == b
	}
	return true
}
