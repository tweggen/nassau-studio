package compile

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// stub is a binding made of texts, for cases that real adapters make hard to see.
type stub struct {
	calls map[string]string // capability to text; "-" is unavailable, no entry is unbound
	names map[string]string // no entry means that nobody speaks for the group
	notes map[string]string // "capability.key" or "group.key" to text
	roles map[string]string
}

func (s stub) Available(capability string) (bool, error) {
	text, ok := s.calls[capability]
	if !ok {
		return false, errors.New("no row in the binding covers this capability")
	}
	return text != "-", nil
}

func (s stub) Call(capability string, args map[string]string) (string, error) {
	text := s.calls[capability]
	for _, name := range slices.Sorted(maps.Keys(args)) {
		text += " " + name + "=" + args[name]
	}
	return text, nil
}

func (s stub) Name(group string) (string, bool, error) {
	if group == "ci" {
		return "", false, errors.New("no row in the binding covers this group")
	}
	if group == "workspace" {
		return "", false, ErrNoSpeaker
	}
	text, ok := s.names[group]
	return text, ok, nil
}

func (s stub) Note(about, key string) (string, bool, error) {
	if about == "ci" {
		return "", false, errors.New("no row in the binding covers this group")
	}
	text, ok := s.notes[about+"."+key]
	return text, ok, nil
}

func (s stub) Role(role string) (string, bool) {
	text, ok := s.roles[role]
	return text, ok
}

func binding() stub {
	return stub{
		calls: map[string]string{
			"tracker.claim": "CLAIM", "tracker.set_state": "SET", "tracker.next": "a|b", "tracker.read": "two\nlines",
			"tracker.link": "", "tracker.release": " ", "knowledge.ask": "ASK", "knowledge.brief": "-", "deployment.live_revision": "-",
		},
		names: map[string]string{"tracker": "Tickets", "codehost": ""},
		notes: map[string]string{"tracker.set_state.merge_guard": "GUARD", "tracker.x_gap": "GAP", "tracker.x_heading": "# H", "tracker.x_item": "- I", "tracker.x_fence": "```"},
		roles: map[string]string{"implementer": "a subagent"},
	}
}

func compileText(t *testing.T, text string, b Binding, tags ...string) (string, error) {
	t.Helper()
	return compileFiles(t, []string{text}, b, tags...)
}

func compileFiles(t *testing.T, texts []string, b Binding, tags ...string) (string, error) {
	t.Helper()
	const manifest = `format = 0
name = "p"
version = "1.0.0"
title = "P"
output = "P.md"
files = [%s]
tags = ["deploys", "has-plans"]
roles = { reviewer = "a fresh session", implementer = "whoever" }
params = { rounds = { value = "3" } }
`
	fsys := fstest.MapFS{}
	var names []string
	for i, text := range texts {
		name := strings.Repeat("p", len(texts)-i) + ".md" // not in the order of the alphabet
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
		names = append(names, `"`+name+`"`)
	}
	fsys["process.toml"] = &fstest.MapFile{Data: fmt.Appendf(nil, manifest, strings.Join(names, ", "))}
	p, err := source.Load(fsys, "src", vocab.Builtin())
	if err != nil {
		t.Fatal(err)
	}
	result, err := Compile(p, b, tags)
	return result.Text, err
}

func doc(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

func TestCompile(t *testing.T) {
	const (
		ifDeploys = `<!-- bahamas:if tags="deploys" -->`
		optional  = `<!-- bahamas:optional-if-unbound -->`
		end       = `<!-- bahamas:end -->`
	)
	section := func(title, attributes string) string {
		return "## " + title + "\n<!-- bahamas:section " + attributes + " -->"
	}
	tests := []struct {
		name string
		text string
		tags []string
		want string
	}{
		// Placeholders
		{"every kind", "{{tracker.claim ticket=A}}, {{tracker.name}}, {{tracker.set_state.note.merge_guard}}, " +
			"{{tracker.note.x_gap}}, {{roles.reviewer}}, {{roles.implementer}}, {{param.rounds}}", nil,
			"CLAIM ticket=A, Tickets, GUARD, GAP, a fresh session, a subagent, 3\n"},
		{"else is not used when there is a value", `{{tracker.claim else "x"}} {{tracker.name else "x"}} {{tracker.note.x_gap else "x"}}`, nil, "CLAIM Tickets GAP\n"},
		{"else", `{{knowledge.brief else "a"}} {{knowledge.name else "b"}} {{tracker.note.fallback else "c"}}`, nil, "a b c\n"},
		{"literal braces", `\{{a}} \\{{b {{tracker.claim}}`, nil, "{{a}} \\{{b CLAIM\n"},
		{"in code spans and code blocks", doc("`{{tracker.claim}}`", "```", "{{tracker.claim}} {{knowledge.brief else \"\"}}", "\\{{", "```"), nil,
			doc("`CLAIM`", "```", "CLAIM", "{{", "```")},

		// Nothing to substitute
		{"line of nothing", doc("a", "  {{tracker.note.fallback}} {{knowledge.note.fallback}}", "b"), nil, doc("a", "b")},
		{"nothing in the middle", "a {{tracker.note.fallback}} b", nil, "a b\n"},
		{"nothing twice", "a {{tracker.note.fallback}} {{tracker.note.fallback}} b", nil, "a b\n"},
		{"nothing before a comma", "a {{tracker.note.fallback}}, b", nil, "a, b\n"},
		{"nothing at the start", "{{tracker.note.fallback}} a", nil, "a\n"},
		{"nothing after the indentation", doc("- x", "  {{tracker.note.fallback}} a"), nil, doc("- x", "  a")},
		{"nothing twice at the start", "{{tracker.note.fallback}} {{tracker.note.fallback}} a", nil, "a\n"},
		{"nothing after a marker", doc("- {{tracker.note.fallback}} a", "- {{tracker.note.fallback}}b"), nil, doc("- a", "- b")},
		{"nothing after the marks of a heading", "## {{tracker.note.fallback}}a", nil, "## a\n"},
		{"nothing at the end", "a {{tracker.note.fallback}}", nil, "a\n"},
		{"end of a changed line", doc("{{tracker.claim}}  ", "a  "), nil, doc("CLAIM", "a  ")},

		// Blocks
		{"if without the tag", doc("a", ifDeploys, "b", end, "c"), nil, doc("a", "c")},
		{"if with the tag", doc("a", ifDeploys, "b", end, "c"), []string{"deploys"}, doc("a", "b", "c")},
		{"if needs every tag", doc("a", `<!-- bahamas:if tags="deploys, has-plans" -->`, "b", end), []string{"deploys"}, doc("a")},
		{"if with every tag", doc("a", `<!-- bahamas:if tags="deploys,has-plans" -->`, "b", end), []string{"has-plans", "deploys"}, doc("a", "b")},
		{"optional, available", doc("a", optional, "{{tracker.claim}}", end), nil, doc("a", "CLAIM")},
		{"optional, call unavailable", doc("a", optional, "x", "{{knowledge.brief}}", end), nil, doc("a")},
		{"optional, call with else", doc("a", optional, `{{knowledge.brief else "x"}}`, end), nil, doc("a", "x")},
		{"optional, name with else", doc("a", optional, `{{knowledge.name else "x"}}`, end), nil, doc("a", "x")},
		{"optional, no name", doc("a", optional, "{{knowledge.name}}", end), nil, doc("a")},
		{"optional, note only", doc("a", optional, "b {{knowledge.brief.note.delivery}}", end), nil, doc("a", "b")},
		{"optional, needs", doc("a", `<!-- bahamas:optional-if-unbound needs="tracker.claim, knowledge.brief" -->`, "b", end), nil, doc("a")},
		{"inner block drops alone", doc(optional, "a", optional, "{{knowledge.brief}}", end, "b", end), nil, doc("a", "b")},
		{"what a tag dropped does not count", doc(optional, "a", ifDeploys, "{{knowledge.brief}}", end, end), nil, doc("a")},
		{"what a tag kept counts", doc("x", optional, "a", ifDeploys, "{{knowledge.brief}}", end, end), []string{"deploys"}, doc("x")},
		{"structure in the source and the text", doc("- {{tracker.note.x_item}}", "", "a {{tracker.note.x_heading}}", "", "```", "{{tracker.note.x_heading}}", "```"), nil,
			doc("- - I", "", "a # H", "", "```", "# H", "```")},
		{"unbound does not matter where a tag drops it", doc("a", ifDeploys, "{{ci.runs}}", end), nil, doc("a")},

		// Sections
		{"numbers and references", doc("# T", "{{ref.b}}", section("A", "id=a"), "## Plain", section("B", "id=b"), "{{ref.a}}", "### C"), nil,
			doc("# T", "§2", "## 1. A", "## Plain", "## 2. B", "§1", "### C")},
		{"dropped section", doc(section("A", "id=a tags=deploys"), "x", "### Y", "## Plain", section("B", "id=b")), nil,
			doc("## Plain", "## 1. B")},
		{"a heading in a code block does not end a section", doc(section("A", "id=a tags=deploys"), "```", "## B", "```", "x", "# Z"), nil, doc("# Z")},
		{"an underlined heading does not end a section", doc(section("A", "id=a tags=deploys"), "Title", "=====", "", "y", "# Z"), nil, doc("# Z")},
		{"optional section", doc(section("A", "id=a optional-if-unbound"), "{{knowledge.brief}}", section("B", "id=b")), nil, doc("## 1. B")},
		{"optional section with needs", doc(section("A", "id=a optional-if-unbound needs=knowledge.brief"), "x", "# Z"), nil, doc("# Z")},
		{"a section ends with its block", doc(ifDeploys, section("A", "id=a"), "x", end, "y"), nil, doc("y")},
		{"a reference dropped with its section", doc("a", ifDeploys, "{{ref.a}}", section("A", "id=a"), end), nil, doc("a")},
		{"placeholder in a heading", section("Use {{tracker.name}}", "id=a"), nil, "## 1. Use Tickets\n"},
		{"placeholder starts a heading", section("{{tracker.name}} first", "id=a"), nil, "## 1. Tickets first\n"},

		// Lists
		{"counting", doc("1. a", "1. b", "", "   more", "", "1. c"), nil, doc("1. a", "2. b", "", "   more", "", "3. c")},
		{"written numbers stay", doc("1. a", "2. b", "3. c"), nil, doc("1. a", "2. b", "3. c")},
		{"text ends a list", doc("1. a", "x", "1. b"), nil, doc("1. a", "x", "1. b")},
		{"a bullet at the same place ends it", doc("1. a", "- x", "1. b"), nil, doc("1. a", "- x", "1. b")},
		{"nested", doc("1. a", "   1. b", "   1. c", "1. d", "   1. e"), nil, doc("1. a", "   1. b", "   2. c", "2. d", "   1. e")},
		{"under bullets", doc("- a", "  1. b", "- c", "  1. d"), nil, doc("- a", "  1. b", "- c", "  1. d")},
		{"other marks", doc("1) a", "1) b", "1.x", "1.x"), nil, doc("1) a", "1) b", "1.x", "1.x")},
		{"a dropped item is not counted", doc("1. a", ifDeploys, "1. b", end, "1. c"), nil, doc("1. a", "2. c")},
		{"a code block in an item", doc("1. a", "   ```", "1. x", "   ```", "1. b"), nil, doc("1. a", "   ```", "1. x", "   ```", "2. b")},
		{"a code block at the marker ends the list", doc("1. a", "```", "x", "```", "1. b"), nil, doc("1. a", "```", "x", "```", "1. b")},
		{"ten items", strings.Repeat("1. a\n", 9) + doc("1. b", "   c", "", "   1. d", "      e", "   ```", " x", "", "   ```", "1. f"), nil,
			"1. a\n2. a\n3. a\n4. a\n5. a\n6. a\n7. a\n8. a\n9. a\n" +
				doc("10. b", "    c", "", "    1. d", "       e", "    ```", "  x", "", "    ```", "11. f")},
		{"ten items in the tenth item", strings.Repeat("1. a\n", 10) + strings.Repeat("   1. b\n", 10) + "      c\n", nil,
			"1. a\n2. a\n3. a\n4. a\n5. a\n6. a\n7. a\n8. a\n9. a\n10. a\n" +
				"    1. b\n    2. b\n    3. b\n    4. b\n    5. b\n    6. b\n    7. b\n    8. b\n    9. b\n    10. b\n" +
				"        c\n"},
		{"substitution in a numbered item", doc("1. a", "1. {{tracker.claim}}"), nil, doc("1. a", "2. CLAIM")},

		// Lines
		{"blank lines", "\n\na\n\n \n\nb\n\n\n", nil, doc("a", "", "b")},
		{"blank lines where a block was", doc("a", "", ifDeploys, "b", end, "", "c"), nil, doc("a", "", "c")},
		{"blank lines in a code block", doc("```", "", "", "a", "```"), nil, doc("```", "", "", "a", "```")},
		{"Windows line ends", "a\r\n\r\nb\r\n", nil, doc("a", "", "b")},
		{"no line end at the end", "a", nil, "a\n"},
		{"a table", doc("| a | {{tracker.claim}} |"), nil, doc("| a | CLAIM |")},
		{"a bar outside a table", "a {{tracker.next}}", nil, "a a|b\n"},
		{"a bar in a code block", doc("```", "| {{tracker.next}}", "```"), nil, doc("```", "| a|b", "```")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := compileText(t, tt.text, binding(), tt.tags...)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestCompileRejects(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"unavailable call", "a\n{{knowledge.brief}}", []string{"src/p.md:2: {{knowledge.brief}}: unavailable"}},
		{"nobody speaks for the group", "{{knowledge.name}}", []string{"src/p.md:1: {{knowledge.name}}: unavailable"}},
		{"unbound call", "{{codehost.open_pr}}", []string{"src/p.md:1: {{codehost.open_pr}}: no row"}},
		{"else does not cover unbound", `{{codehost.open_pr else "x"}}`, []string{"src/p.md:1: {{codehost.open_pr}}: no row"}},
		{"unbound in an optional block, reported once", "<!-- bahamas:optional-if-unbound -->\n{{codehost.open_pr}}\n<!-- bahamas:end -->",
			[]string{"src/p.md:2: {{codehost.open_pr}}: no row"}},
		{"blank text", "{{tracker.release}}", []string{"src/p.md:1: {{tracker.release}}: the adapter's text for it is empty"}},
		{"heading from an adapter", "{{tracker.note.x_heading}}", []string{"src/p.md:1: the text that is substituted at the start"}},
		{"list item from an adapter, indented", "a\n  {{tracker.note.x_item}} b", []string{"src/p.md:2: the text that is substituted at the start"}},
		{"code block ended by an adapter", "```\n{{tracker.note.x_fence}}\n```", []string{"src/p.md:2: the text that is substituted at the start"}},
		{"heading left by nothing", "{{tracker.note.fallback}} # a", []string{"src/p.md:1: the text that is substituted at the start"}},
		{"unbound with else, in a part that is dropped", "<!-- bahamas:optional-if-unbound needs=knowledge.brief -->\n{{codehost.open_pr else \"x\"}} {{ci.name else \"y\"}}\n<!-- bahamas:end -->",
			[]string{"src/p.md:2: {{codehost.open_pr}}: no row", "src/p.md:2: {{ci.name}}: no row"}},
		{"unbound note in a part that is dropped", "<!-- bahamas:optional-if-unbound needs=knowledge.brief -->\n{{ci.note.fallback}}\n<!-- bahamas:end -->",
			[]string{"src/p.md:2: {{ci.note.fallback}}: no row"}},
		{"unbound group in an optional block", "<!-- bahamas:optional-if-unbound -->\n{{ci.name}}\n<!-- bahamas:end -->",
			[]string{"src/p.md:2: {{ci.name}}: no row"}},
		{"unbound in needs", "<!-- bahamas:optional-if-unbound needs=codehost.open_pr -->\nx\n<!-- bahamas:end -->",
			[]string{"src/p.md:1: needs: codehost.open_pr: no row"}},
		{"role without wording", "{{roles.owner}}", []string{"src/p.md:1: {{roles.owner}}: neither the binding nor process.toml"}},
		{"reference to a dropped section", "{{ref.a}}\n## A\n<!-- bahamas:section id=a tags=deploys -->", []string{"src/p.md:1: {{ref.a}}: this section was dropped"}},
		{"empty call", "a {{tracker.link}} b", []string{"src/p.md:1: {{tracker.link}}: the adapter's text for it is empty"}},
		{"empty name", "{{codehost.name}}", []string{"src/p.md:1: {{codehost.name}}: the adapter's text for it is empty"}},
		{"line break", "{{tracker.read}}", []string{"src/p.md:1: {{tracker.read}}: the text for it contains a line break"}},
		{"bar in a table", "a\n\n  | {{tracker.next}} |", []string{"src/p.md:3: {{tracker.next}}: the text for it contains |"}},
		{"bare marker", "- {{tracker.note.fallback}}\n1. {{tracker.note.fallback}}\n* {{tracker.note.fallback}} {{tracker.note.fallback}}",
			[]string{"src/p.md:1: nothing is left of this list item", "src/p.md:2: nothing is left of this list item", "src/p.md:3: nothing is left of this list item"}},
		{"bare heading", "### {{tracker.note.fallback}}\n## {{tracker.note.fallback}}\n<!-- bahamas:section id=a -->",
			[]string{"src/p.md:1: nothing is left of this heading", "src/p.md:2: nothing is left of this heading"}},
		{"all problems in one run", "{{roles.owner}}\n{{knowledge.brief}}", []string{"src/p.md:1: {{roles.owner}}", "src/p.md:2: {{knowledge.brief}}"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := compileText(t, tt.text, binding())
			var problems diag.Problems
			if !errors.As(err, &problems) {
				t.Fatalf("got %q and error %v", got, err)
			}
			if len(problems) != len(tt.want) {
				t.Fatalf("%d problems, want %d:\n%v", len(problems), len(tt.want), err)
			}
			for i, p := range problems {
				if !strings.HasPrefix(p.Error(), tt.want[i]) {
					t.Errorf("problem %d is\n  %s\nwant\n  %s", i+1, p.Error(), tt.want[i])
				}
			}
		})
	}
}

// The time grew with the cube of the depth, and for what is left out with its square: these took more than a minute
// and 19 seconds.
func TestDeepBlocks(t *testing.T) {
	tests := []struct {
		name, needs string
		n, want     int // blocks and lines
	}{
		{"all there", "tracker.claim", 6000, 6000},
		{"all left out", "knowledge.brief", 24000, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := binding()
			b.calls["tracker.claim"], b.calls["knowledge.brief"] = "claim", "-"
			text := strings.Repeat("<!-- bahamas:optional-if-unbound needs=\""+tt.needs+"\" -->\n- {{tracker.claim ticket=\"a\"}}\n", tt.n) +
				strings.Repeat("<!-- bahamas:end -->\n", tt.n)
			start := time.Now()
			got, err := compileText(t, "Text.\n\n"+text, b)
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("compiling took %s", took)
			}
			if err != nil {
				t.Fatal(err)
			}
			if lines := strings.Count(got, "- claim"); lines != tt.want {
				t.Errorf("%d lines, want %d", lines, tt.want)
			}
		})
	}
}

func TestSeveralFiles(t *testing.T) {
	got, err := compileFiles(t, []string{"1. a", "1. b\n<!-- bahamas:if tags=deploys -->\nx", "y\n<!-- bahamas:end -->\nz\n"}, binding())
	if want := doc("1. a", "", "2. b", "z"); err != nil || got != want {
		t.Errorf("got\n%s\nerror %v, want\n%s", got, err, want)
	}
}

func TestUnknownTag(t *testing.T) {
	if _, err := compileText(t, "a", binding(), "nope"); err == nil || err.Error() != "the process p has no tag nope" {
		t.Errorf("error is %v", err)
	}
}

// The example of the plan (§3.2), with a second binding that differs in one capability.
const example = `# Example

## Ticket lifecycle
<!-- bahamas:section id=lifecycle tags="has-plans" optional-if-unbound needs="tracker.claim" -->

1. Claim the ticket: {{tracker.claim}}.
<!-- bahamas:if tags="deploys" -->
1. Before saying a fix is live, compare the deployed revision with the merge commit.
<!-- bahamas:end -->
<!-- bahamas:optional-if-unbound needs="knowledge.brief" -->
1. Read {{knowledge.brief path="the path in hand"}} first.
<!-- bahamas:end -->
1. Ask first ({{knowledge.ask}}), see {{ref.lifecycle}}.
`

func TestExample(t *testing.T) {
	got, err := compileText(t, example, binding(), "has-plans", "deploys")
	if err != nil {
		t.Fatal(err)
	}
	want := doc("# Example", "", "## 1. Ticket lifecycle", "", "1. Claim the ticket: CLAIM.",
		"2. Before saying a fix is live, compare the deployed revision with the merge commit.",
		"3. Ask first (ASK), see §1.")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRebindingChangesOnlyTheLinesThatUseIt(t *testing.T) {
	other := binding()
	other.calls["knowledge.ask"] = "SEARCH somewhere else entirely"
	a, errA := compileText(t, example, binding(), "has-plans")
	b, errB := compileText(t, example, other, "has-plans")
	if errA != nil || errB != nil {
		t.Fatal(errA, errB)
	}
	linesA, linesB := strings.Split(a, "\n"), strings.Split(b, "\n")
	if len(linesA) != len(linesB) {
		t.Fatalf("%d and %d lines", len(linesA), len(linesB))
	}
	changed := 0
	for i := range linesA {
		if linesA[i] != linesB[i] {
			changed++
			if !strings.Contains(linesA[i], "ASK") {
				t.Errorf("line %d changed: %q", i+1, linesA[i])
			}
		}
	}
	if changed != 1 {
		t.Errorf("%d lines changed, want 1", changed)
	}
}

func TestCompilingTwiceGivesTheSame(t *testing.T) {
	text := example
	for i := range 40 {
		text += fmt.Sprintf("\n## S%d\n<!-- bahamas:section id=s%d -->\n{{tracker.claim ticket=a branch=b}} {{ref.s%d}}\n", i, i, 39-i)
	}
	first, err := compileText(t, text, binding(), "has-plans")
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		if again, err := compileText(t, text, binding(), "has-plans"); err != nil || again != first {
			t.Fatalf("a later run differs (%v)", err)
		}
	}
	if !strings.Contains(first, "§41") {
		t.Error("the text has no reference to the last section")
	}
}

// The stub has a capability row for workspace but no group row.
func TestNoSpeaker(t *testing.T) {
	const (
		optional = "<!-- bahamas:optional-if-unbound -->"
		end      = "<!-- bahamas:end -->"
	)
	compile := func(text string) (Result, error) {
		p, err := source.Load(fstest.MapFS{
			"process.toml": {Data: []byte("format = 0\nname = \"p\"\nversion = \"1.0.0\"\ntitle = \"P\"\noutput = \"P.md\"\nfiles = [\"p.md\"]\n")},
			"p.md":         {Data: []byte(text)},
		}, "src", vocab.Builtin())
		if err != nil {
			t.Fatal(err)
		}
		return Compile(p, binding(), nil)
	}
	tests := []struct {
		name, text, want string
		warnings         []string // the start of each
	}{
		{"dropped", doc("a", optional, "{{workspace.name}}", end), "a\n",
			[]string{"src/p.md:2: this part is dropped, because it uses {{workspace.name}}: only single capabilities"}},
		{"dropped section", doc("a", "## B", "<!-- bahamas:section id=b optional-if-unbound -->", "{{workspace.name}}"), "a\n",
			[]string{"src/p.md:3: this part is dropped"}},
		{"used twice", doc("a", optional, "{{workspace.name}} {{workspace.name}}", end), "a\n", []string{"src/p.md:2: "}},
		{"else", doc("a", optional, `{{workspace.name else "b"}}`, end), "a\nb\n", nil},
		{"unavailable is a decision", doc("a", optional, "{{knowledge.name}}", end), "a\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := compile(tt.text)
			if err != nil || result.Text != tt.want {
				t.Errorf("got %q, %v; want %q", result.Text, err, tt.want)
			}
			if len(result.Warnings) != len(tt.warnings) {
				t.Fatalf("warnings are %v, want %d", result.Warnings, len(tt.warnings))
			}
			for i, w := range result.Warnings {
				if !strings.HasPrefix(w.Error(), tt.warnings[i]) {
					t.Errorf("warning is %q, want %q", w.Error(), tt.warnings[i])
				}
			}
		})
	}
	if _, err := compile("{{workspace.name}}\n"); err == nil || !strings.Contains(err.Error(), "only single capabilities of this group are bound") {
		t.Errorf("outside an optional part the error is %v", err)
	}
}
