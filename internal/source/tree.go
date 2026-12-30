package source

import (
	"fmt"
	"regexp"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
)

// NodeKind says what a node of the text is.
type NodeKind int

// The kinds of nodes.
const (
	Text NodeKind = iota
	Root
	Block    // from an opening directive to its end
	Section  // from a level 2 heading with a section directive to where the section ends
	Addition // the text that an overlay adds to a section of the process
)

// Node is a line, or a part of the text that can be dropped as a whole.
type Node struct {
	Kind NodeKind
	Pos  diag.Pos // of the directive, or of the line

	Line *Line // for Text

	Tags     []string // all have to be set
	Optional bool     // dropped if something it depends on is unavailable
	Needs    []string // capabilities it depends on besides those it calls
	ID       string   // for Section; for Addition, the section it is added to
	Children []*Node  // for a Section, the first one is the heading
}

var (
	directiveMark  = regexp.MustCompile(`(?i)<!--[ \t]*bahamas[ \t]*:`)
	misspelled     = regexp.MustCompile(`(?i)^[ \t]*<!--[ \t]*bahamas\b`)
	opening        = regexp.MustCompile(`^(add|if|optional-if-unbound)\b`)
	directiveStart = regexp.MustCompile(`^[ \t]*<!--[ \t]*bahamas:`)
)

// parse builds the tree of blocks and sections. It adds the sections to ids, where theirs cannot be yet.
func parse(lines []*Line, ids map[string]diag.Pos, overlay bool, problems *diag.List) *Node {
	p := &parser{problems: problems, ids: ids, overlay: overlay}
	p.open = []*Node{{Kind: Root}}
	for i, l := range lines {
		var previous *Line
		if i > 0 {
			previous = lines[i-1]
		}
		p.line(l, previous)
	}
	p.closeSection()
	for _, n := range p.open[1:] {
		if n.Kind != Section {
			problems.Add(n.Pos, "the block that starts here is not closed")
		}
	}
	return p.open[0]
}

type parser struct {
	problems *diag.List
	open     []*Node // from the root to the innermost open node
	ids      map[string]diag.Pos
	overlay  bool
}

func (p *parser) top() *Node { return p.open[len(p.open)-1] }

func (p *parser) push(n *Node) {
	p.top().Children = append(p.top().Children, n)
	p.open = append(p.open, n)
}

func (p *parser) closeSection() {
	if p.top().Kind == Section {
		p.open = p.open[:len(p.open)-1]
	}
}

func (p *parser) line(l, previous *Line) {
	if !l.Fenced {
		if at := directiveStart.FindStringIndex(l.raw); at != nil {
			p.directive(l, previous, l.raw[at[1]:])
			return
		}
		if misspelled.MatchString(l.raw) {
			p.problems.Add(l.Pos, "a comment cannot start with the word bahamas unless it is a directive, and that starts with <!-- bahamas: in lower case, directly followed by its name")
		} else if directiveMark.MatchString(l.raw) {
			p.problems.Add(l.Pos, "a directive has to stand on its own line")
		}
	}
	if level := l.Level(); level == 1 || level == 2 {
		p.closeSection()
		for _, n := range p.open {
			if n.Kind == Section {
				p.problems.Add(l.Pos, "this heading ends section %s, but the block opened at %s is still open",
					n.ID, p.top().Pos)
				break
			}
		}
	}
	p.top().Children = append(p.top().Children, &Node{Kind: Text, Pos: l.Pos, Line: l})
}

// directive reads the directive on line l; s is what follows "bahamas:".
func (p *parser) directive(l, previous *Line, s string) {
	tokens, n, err := syntax.Tokenize(s, "-->")
	if err == nil && strings.TrimSpace(s[n:]) != "" {
		err = fmt.Errorf("a directive has to stand on its own line")
	}
	if err == nil && (len(tokens) == 0 || tokens[0].Key != "" || tokens[0].Quoted) {
		err = fmt.Errorf("its name is missing")
	}
	if err != nil {
		p.problems.Add(l.Pos, "directive: %s", err)
		if opening.MatchString(s) {
			p.push(&Node{Kind: Block, Pos: l.Pos}) // or its end would be reported as well
		}
		return
	}
	name := tokens[0].Value
	node := &Node{Kind: Block, Pos: l.Pos}
	bad := func(format string, args ...any) {
		p.problems.Add(l.Pos, "%s: %s", name, fmt.Sprintf(format, args...))
	}

	switch name {
	case "end":
		if len(tokens) > 1 {
			bad("takes no attributes")
		}
		p.closeSection()
		if kind := p.top().Kind; kind != Block && kind != Addition {
			bad("there is no open block")
			return
		}
		p.open = p.open[:len(p.open)-1]
	case "add":
		p.closeSection()
		if !p.overlay {
			bad("belongs in an overlay")
		} else if p.top().Kind != Root {
			bad("cannot stand in another block")
		}
		node.Kind = Addition
		p.attributes(node, tokens[1:], bad, "to")
		if node.ID == "" {
			bad("to is missing")
		}
		p.push(node)
	case "if":
		p.attributes(node, tokens[1:], bad, "tags")
		if node.Tags == nil {
			bad("tags is missing")
		}
		p.push(node)
	case "optional-if-unbound":
		p.attributes(node, tokens[1:], bad, "needs")
		node.Optional = true
		p.push(node)
	case "section":
		p.attributes(node, tokens[1:], bad, "id", "tags", "needs", "optional-if-unbound")
		if node.ID == "" {
			bad("id is missing")
		}
		if node.Needs != nil && !node.Optional {
			bad("needs has no effect without optional-if-unbound")
		}
		if first, ok := p.ids[node.ID]; ok {
			bad("the id %s is already used at %s", node.ID, first)
		}
		p.ids[node.ID] = l.Pos
		siblings := p.top().Children
		if previous == nil || previous.Level() != 2 || len(siblings) == 0 || siblings[len(siblings)-1].Line != previous {
			bad("has to follow a level 2 heading on the next line")
			return
		}
		if strings.Trim(previous.raw, "# \t") == "" {
			p.problems.Add(previous.Pos, "the heading of a section cannot be empty")
		}
		node.Kind = Section
		node.Children = []*Node{siblings[len(siblings)-1]}
		p.top().Children = siblings[:len(siblings)-1]
		p.push(node)
	default:
		if p.overlay {
			bad("there is no such directive; there are add, section, if, optional-if-unbound and end")
			return
		}
		bad("there is no such directive; there are section, if, optional-if-unbound and end")
	}
}

func (p *parser) attributes(node *Node, tokens []syntax.Token, bad func(string, ...any), allowed ...string) {
	seen := map[string]bool{}
	for _, t := range tokens {
		name, flag := t.Key, false
		if name == "" {
			name, flag = t.Value, true
		}
		known := false
		for _, a := range allowed {
			known = known || a == name
		}
		switch {
		case !known || t.Quoted && flag:
			bad("there is no attribute %q; there are %s", name, strings.Join(allowed, ", "))
			continue
		case seen[name]:
			bad("%s is given twice", name)
		case flag != (name == "optional-if-unbound"):
			if flag {
				bad("%s needs a value", name)
			} else {
				bad("%s takes no value", name)
			}
			continue
		}
		seen[name] = true
		switch name {
		case "id", "to":
			if !syntax.IsWord(t.Value) {
				bad("the id %q is not a lower-case word", t.Value)
			}
			node.ID = t.Value
		case "tags":
			node.Tags = split(t.Value, name, bad)
		case "needs":
			node.Needs = split(t.Value, name, bad)
		case "optional-if-unbound":
			node.Optional = true
		}
	}
}

func split(s, name string, bad func(string, ...any)) []string {
	items := strings.Split(s, ",")
	for i := range items {
		items[i] = strings.TrimSpace(items[i])
		if items[i] == "" {
			bad("%s has an empty entry", name)
		}
	}
	return items
}
