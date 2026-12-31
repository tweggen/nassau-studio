package compile

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/vocab"
)

const (
	ifDeploys = `<!-- bahamas:if tags="deploys" -->`
	optional  = `<!-- bahamas:optional-if-unbound -->`
	end       = `<!-- bahamas:end -->`
	toA       = `<!-- bahamas:add to=a -->`
	secA      = "## A\n<!-- bahamas:section id=a -->"
	secB      = "## B\n<!-- bahamas:section id=b -->"
	secX      = "## X\n<!-- bahamas:section id=x -->"
	secY      = "## Y\n<!-- bahamas:section id=y -->"
)

// overlaid returns the process with an overlay for each text. The first one is z, the second one y.
func overlaid(t *testing.T, process string, overlays ...string) *source.Process {
	t.Helper()
	v := vocab.Builtin()
	p, err := source.Load(fstest.MapFS{
		"process.toml": {Data: []byte("format = 0\nname = \"p\"\nversion = \"1.0.0\"\ntitle = \"P\"\noutput = \"P.md\"\nfiles = [\"p.md\"]\ntags = [\"deploys\", \"has-plans\"]\n[params.days]\nvalue = \"3\"\ntightens = \"down\"\n")},
		"p.md":         {Data: []byte(process)},
	}, "src", v)
	if err != nil {
		t.Fatal(err)
	}
	var all []*source.Overlay
	for i, text := range overlays {
		name := string(rune('z' - i))
		o, err := source.LoadOverlay(fstest.MapFS{
			"overlay.toml": {Data: []byte("format = 0\nname = \"" + name + "\"\nprocess = \"p\"\nfiles = [\"o.md\"]\n[params]\ndays = \"2\"\n")},
			"o.md":         {Data: []byte(text)},
		}, name, p, v)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, o)
	}
	p, err = p.With(all)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOverlays(t *testing.T) {
	add := func(lines ...string) string { return doc(toA, strings.Join(lines, "\n"), end) }
	tests := []struct {
		name     string
		process  string
		overlays []string
		tags     []string
		want     string
		warning  string // the start; empty if there is none
	}{
		// Where an addition stands
		{"section that ends with a blank line", doc(secA, "", "a", "", secB, "b"), []string{add("x")}, nil,
			doc("## 1. A", "", "a", "", "x", "", "## 2. B", "b"), ""},
		{"section that ends without a blank line", doc(secA, "a", secB, "b"), []string{add("x")}, nil,
			doc("## 1. A", "a", "", "x", "", "## 2. B", "b"), ""},
		{"section at the end of the file", secA + "\na", []string{add("x")}, nil, doc("## 1. A", "a", "", "x"), ""},
		{"section without text", doc(secA, secB), []string{add("x")}, nil, doc("## 1. A", "", "x", "", "## 2. B"), ""},
		{"section before the end of a block", doc(ifDeploys, secA, "a", end, "b"), []string{add("x")}, []string{"deploys"},
			doc("## 1. A", "a", "", "x", "", "b"), ""},
		{"section before the end of a block and a blank line", doc(ifDeploys, secA, "a", "", end, "b", "", "c"), []string{add("x")}, []string{"deploys"},
			doc("## 1. A", "a", "", "x", "", "b", "", "c"), ""},
		{"section that ends with a block", doc(secA, "a", ifDeploys, "b", end, "# C"), []string{add("x")}, []string{"deploys"},
			doc("## 1. A", "a", "b", "", "x", "", "# C"), ""},
		{"section that ends with code", doc(secA, "```", "", "a", "", "```", secB), []string{add("```", "", "x", "", "```")}, nil,
			doc("## 1. A", "```", "", "a", "", "```", "", "```", "", "x", "", "```", "", "## 2. B"), ""},
		{"list that goes on", doc(secA, "1. a", "1. b", secB), []string{add("1. x", "   y")}, nil,
			doc("## 1. A", "1. a", "2. b", "", "3. x", "   y", "", "## 2. B"), ""},
		{"list that goes on after ten items", doc(secA, strings.Repeat("1. a\n", 9)), []string{add("1. x", "   ```", "   y", "   ```")}, nil,
			doc("## 1. A", "1. a", "2. a", "3. a", "4. a", "5. a", "6. a", "7. a", "8. a", "9. a", "", "10. x", "    ```", "    y", "    ```"), ""},
		{"two overlays, in the order of their names", doc(secA, "a"), []string{add("z"), add("y")}, nil, doc("## 1. A", "a", "", "y", "", "z"), ""},
		{"two additions of one overlay", doc(secA, "a"), []string{add("x", "") + "\n\n" + add("", "y")}, nil, doc("## 1. A", "a", "", "x", "", "y"), ""},

		// Where sections stand
		{"section at the end", doc("# T", secA, "a"), []string{doc(secX, "x {{ref.a}} {{ref.x}}")}, nil, doc("# T", "## 1. A", "a", "", "## 2. X", "x §1 §2"), ""},
		{"before a heading without a number", doc(secA, "a", "## End", "e"), []string{doc(secX, "x")}, nil,
			doc("## 1. A", "a", "", "## 2. X", "x", "", "## End", "e"), ""},
		{"not in the text after a block", doc(ifDeploys, secA, "a", end, "b", "### c", "```", "# d", "```", "# End"), []string{doc(secX, "x")}, []string{"deploys"},
			doc("## 1. A", "a", "b", "### c", "```", "# d", "```", "", "## 2. X", "x", "", "# End"), ""},
		{"no tag of the process drops it", doc("a", ifDeploys, secA, "a", "## Plain", end), []string{doc(secX, "x")}, nil, doc("a", "", "## 1. X", "x"), ""},
		{"no numbered section", doc("# T", "a", "## B", "b"), []string{doc(secX, "x")}, nil, doc("# T", "a", "## B", "b", "", "## 1. X", "x"), ""},
		{"of two overlays", doc(secA, "a"), []string{doc(secX, "x"), doc(secY, "y")}, nil, doc("## 1. A", "a", "", "## 2. Y", "y", "", "## 3. X", "x"), ""},
		{"its own tag drops it", doc(secA, "a"), []string{"## X\n<!-- bahamas:section id=x tags=deploys -->\nx"}, nil, doc("## 1. A", "a"), ""},

		// What is left out
		{"addition to a section that a tag drops", doc("a", "## A\n<!-- bahamas:section id=a tags=deploys -->", "b"), []string{add("x")}, nil, doc("a"), ""},
		{"addition to a section in a block that a tag drops", doc("a", ifDeploys, secA, end), []string{add("x")}, nil, doc("a"), ""},
		{"addition to a section that a tool drops", doc("a", "## A\n<!-- bahamas:section id=a optional-if-unbound -->", "{{knowledge.brief}}"), []string{add("x", "y")}, nil,
			doc("a"), "z/o.md:1: this addition is left out with the section a,"},
		{"addition to a section in a block that a tool drops", doc("a", `<!-- bahamas:optional-if-unbound needs="knowledge.brief" -->`, secA, end), []string{add("x")}, nil,
			doc("a"), "z/o.md:1: this addition is left out with the section a,"},
		{"addition of which a tag leaves nothing, to a section that a tool drops", doc("a", "## A\n<!-- bahamas:section id=a optional-if-unbound -->", "{{knowledge.brief}}"),
			[]string{add("", ifDeploys, "x", end)}, nil, doc("a"), ""},
		{"blocks in an addition", doc(secA, "a"), []string{add(ifDeploys, "x", end, optional, "{{knowledge.brief}}", end, "y")}, nil, doc("## 1. A", "a", "", "y"), ""},
		{"nothing left of an addition", doc(ifDeploys, secA, "a", end, "b"), []string{add("", "{{tracker.note.fallback}}", "", optional, "{{knowledge.brief}}", end, "")}, []string{"deploys"},
			doc("## 1. A", "a", "b"), ""},

		// The third example of the plan: what an addition needs does not count for the process.
		{"unavailable tool in an optional section, with else", doc("## A\n<!-- bahamas:section id=a optional-if-unbound -->", "a"), []string{add(`x {{knowledge.brief else "y"}}`)}, nil,
			doc("## 1. A", "a", "", "x y"), ""},
		{"unavailable tool in an optional section, in a block", doc(optional, "## A\n<!-- bahamas:section id=a optional-if-unbound -->", "a", end),
			[]string{add("x", optional, "{{knowledge.brief}} {{workspace.name}}", end)}, nil, doc("## 1. A", "a", "", "x"), "z/o.md:3: this part is dropped, because it uses {{workspace.name}}"},

		{"stricter parameter", doc(secA, "{{param.days}} days"), []string{add("{{param.days}}")}, nil, doc("## 1. A", "2 days", "", "2"), ""},
		{"only a parameter", doc(secA, "{{param.days}} days"), []string{""}, nil, doc("## 1. A", "2 days"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Compile(overlaid(t, tt.process, tt.overlays...), binding(), tt.tags)
			if err != nil {
				t.Fatal(err)
			}
			if got.Text != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got.Text, tt.want)
			}
			switch {
			case tt.warning == "" && len(got.Warnings) > 0, len(got.Warnings) > 1,
				tt.warning != "" && (len(got.Warnings) == 0 || !strings.HasPrefix(got.Warnings[0].Error(), tt.warning)):
				t.Errorf("warnings are %v, want %q", got.Warnings, tt.warning)
			}
		})
	}
}

func TestOverlaysRejected(t *testing.T) {
	add := func(lines ...string) string { return doc(toA, strings.Join(lines, "\n"), end) }
	optionalA := doc("## A\n<!-- bahamas:section id=a optional-if-unbound -->", "a")
	inBlock := func(before, after string) string { return doc(ifDeploys, secA, before, end, after) }
	const change = "the overlays change the process, which they cannot. Without them, this line is "
	tests := []struct {
		name    string
		process string
		overlay string
		want    string
	}{
		{"unavailable tool", optionalA, add("x", "{{knowledge.brief}}"), "z/o.md:3: {{knowledge.brief}}: unavailable in this binding"},
		{"unbound tool", optionalA, add("{{ci.runs}}"), "z/o.md:2: {{ci.runs}}: no row"},
		{"unbound tool, in a section that a tool drops", doc("## A\n<!-- bahamas:section id=a optional-if-unbound -->", "{{knowledge.brief}}"), add("{{ci.runs}}"),
			"z/o.md:2: {{ci.runs}}: no row"},
		{"reference to a section that is dropped", doc(secA, "a", "## B\n<!-- bahamas:section id=b tags=deploys -->"), add("{{ref.b}}"), "z/o.md:2: {{ref.b}}: this section was dropped"},
		{"process that does not compile alone", doc(secA, "{{knowledge.brief}}"), add("x"), "src/p.md:3: {{knowledge.brief}}: unavailable"},

		// Only the compiled text shows these.
		{"HTML from an else text", doc(secA, "a"), add(`x {{knowledge.brief else "<!--"}}`), `z/o.md:2: as compiled, "x <!--": an overlay cannot have HTML`},
		{"heading under a list item", doc(secA, "a"), add(`- {{knowledge.brief else "# x"}}`), `z/o.md:2: as compiled, "- # x": an overlay can have a heading`},
		{"line under a text that a tag brings there", doc(secA, "a"), add("x", ifDeploys, "", "y", end, "{{tracker.note.fallback}}---"), `z/o.md:7: as compiled, "---": this line makes a heading`},
		{"indented, after the line before is dropped", doc(secA, "- a"), add("<!-- bahamas:optional-if-unbound needs=knowledge.brief -->", "- x", end, "  y"), `z/o.md:5: as compiled, "  y": a part of an overlay has to start at the left margin`},
		{"indented, after a note that is nothing", doc(secA, "- a"), add("{{tracker.note.fallback}}   y"), `z/o.md:2: as compiled, "  y": a part of an overlay has to start at the left margin`},
		{"in a section", doc(secA, "a"), doc(secX, "", `{{knowledge.brief else "<b>"}}`), `z/o.md:4: as compiled, "<b>": an overlay cannot have HTML`},

		// The text of the process goes on after the block with the section.
		{"numbered list", inBlock("1. a", "1. b"), add("x"), `src/p.md:6: ` + change + `"2. b"; with them, "1. b" stands in its place`},
		{"numbered list that the addition goes on with", inBlock("1. a", "1. b"), add("1. x"), `src/p.md:6: ` + change + `"2. b"; with them, "3. b" stands in its place`},
		{"text of a list item", inBlock("- a", "  b"), add("- x"), `src/p.md:6: ` + change + `"  b"; with them, it is torn from`},
		{"text of a list item, after a blank line", inBlock("- a\n", "  b"), add("- x"), `src/p.md:7: ` + change + `"  b"; with them, it is torn from`},
		{"row of a table", inBlock("| a |\n|---|", "| b |"), add("x"), `src/p.md:7: ` + change + `"| b |"; with them, it is torn from`},
		{"heading", inBlock("a", "==="), add("x"), `src/p.md:6: ` + change + `"==="; with them, it is torn from`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tags := []string{"deploys"}
			if strings.Contains(tt.name, "dropped") {
				tags = nil
			}
			got, err := Compile(overlaid(t, tt.process, tt.overlay), binding(), tags)
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("got\n%s\nand error %v\nwant %s", got.Text, err, tt.want)
			}
		})
	}
	// A line that is not torn from anything is no error.
	for _, after := range []string{"| b |", "---", "- b"} {
		if _, err := Compile(overlaid(t, inBlock("- a\n", after), add("x")), binding(), []string{"deploys"}); err != nil {
			t.Errorf("%s after a blank line: %v", after, err)
		}
	}
}

// Here the lines of an overlay stand in the process as if they were its own, so none of the rules for
// additions applies. The comparison has to find what they do.
func TestComparisonAlone(t *testing.T) {
	tests := []struct {
		name    string
		process string
		text    string // of the overlay
		at      int    // before which child of the section
		want    string
	}{
		{"what it needs drops the section", doc("a", "## A\n<!-- bahamas:section id=a optional-if-unbound -->", "b", secB), "{{knowledge.brief}}", 2,
			`src/p.md:2: the overlays change the process, which they cannot. Without them, this line is "## 1. A"; with them, "## 1. B" stands in its place`},
		{"what it needs drops the last section", doc("a", "## A\n<!-- bahamas:section id=a optional-if-unbound -->", "b"), "{{knowledge.brief}}", 2,
			`src/p.md:2: the overlays change the process, which they cannot. Without them, this line is "## 1. A"; with them, it is missing`},
		{"another number for a list item", doc(secA, "1. a", "1. b"), "1. x", 2,
			`src/p.md:4: the overlays change the process, which they cannot. Without them, this line is "2. b"; with them, "3. b" stands in its place`},
		{"a list item that starts again", doc(secA, "1. a", "1. b"), "x", 2,
			`src/p.md:4: the overlays change the process, which they cannot. Without them, this line is "2. b"; with them, "1. b" stands in its place`},
		{"another number for a section", doc(secA, "a", secB), "## X\n<!-- bahamas:section id=x -->", 2,
			`src/p.md:4: the overlays change the process, which they cannot. Without them, this line is "## 2. B"; with them, "## 3. B" stands in its place`},
		{"no change", doc(secA, "- a", "- b"), "- x", 2, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want, _, err := compile(overlaid(t, tt.process), binding(), nil)
			if err != nil {
				t.Fatal(err)
			}
			p := overlaid(t, tt.process)
			var added []*source.Node
			if strings.HasPrefix(tt.text, "## ") {
				added = overlaid(t, tt.process, tt.text).Sections
			} else {
				added = overlaid(t, tt.process, doc(toA, tt.text, end)).Additions["a"][0].Children
			}
			for _, n := range p.Root.Children {
				if n.ID == "a" {
					n.Children = slices.Insert(n.Children, tt.at, added...)
				}
			}
			out, _, err := compile(p, binding(), nil)
			if err != nil {
				t.Fatal(err)
			}
			err = checkUnchanged(want, out)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || err.Error() != tt.want) {
				t.Errorf("got  %v\nwant %s", err, tt.want)
			}
		})
	}
}

func TestCheckUnchanged(t *testing.T) {
	// A line that starts with + is one of an overlay.
	lines := func(s string) (out []outLine) {
		for i, text := range strings.Split(s, "|") {
			l := outLine{text: text}
			l.pos.File, l.pos.Line = "f", i+1
			if text, ok := strings.CutPrefix(text, "+"); ok {
				l.text, l.added = text, true
			}
			out = append(out, l)
		}
		return out
	}
	for _, tt := range []struct{ name, want, out, err string }{
		{"the same", "a||b", "a||b", ""},
		{"added at the start", "a||b", "+x||a||b", ""},
		{"added at the end", "a||b", "a||b||+x", ""},
		{"added between", "a||b", "a||+x||+y||b", ""},
		{"added where there was no blank line", "a|b", "a||+x||b", ""},
		{"a line is gone", "a|b|c", "a||+x||c", `f:2: the overlays change the process, which they cannot. Without them, this line is "b"; with them, "c" stands`},
		{"the last line is gone", "a|b", "a||+x", `"b"; with them, it is missing`},
		{"the order", "a|b", "b|a||+x", `f:1: the overlays change the process, which they cannot. Without them, this line is "a"; with them, "b" stands`},
		{"a line more", "a", "a||+x||b", `f:5: the overlays change the process, which they cannot. With them, it has one more line, "b"`},
		{"white space at the end", "a |b", "a|b||+x", `"a "; with them, "a" stands`},
		{"a blank line is gone elsewhere", "a||b|c", "a|b|c||+x", `""; with them, "b" stands`},
		{"a blank line more elsewhere", "a|b", "a||b||+x", `"b"; with them, "" stands`},
		{"the text of an overlay instead of a line", "a|b", "a||+b", `"b"; with them, it is missing`},
	} {
		err := checkUnchanged(lines(tt.want), lines(tt.out))
		if tt.err == "" && err != nil || tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)) {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}
