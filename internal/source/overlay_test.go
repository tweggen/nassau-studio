package source

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"go.nassau-records.de/bahamas/internal/vocab"
)

const overlayManifest = `format = 0
name = "extra"
process = "example"
files = ["o.md"]

[params]
"review.min_rounds" = "2"
`

// forOverlays is the process that the overlays here are for.
func forOverlays(t *testing.T) *Process {
	t.Helper()
	more := strings.Replace(validManifest, "[params.", "[params.word]\nvalue = \"x\"\ntightens = \"up\"\n[params.free]\nvalue = \"1\"\n[params.days]\nvalue = \"10\"\ntightens = \"down\"\n[params.", 1)
	p, err := load(more, map[string]string{"a.md": "## One\n<!-- bahamas:section id=one -->\nx\n## Two\n<!-- bahamas:section id=two -->\n"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func loadOverlay(p *Process, manifest string, files map[string]string) (*Overlay, error) {
	fsys := fstest.MapFS{OverlayName: {Data: []byte(manifest)}}
	for name, text := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return LoadOverlay(fsys, "over", p, vocab.Builtin())
}

func TestOverlayManifest(t *testing.T) {
	replace := func(old, new string) string {
		if strings.Count(overlayManifest, old) != 1 {
			panic(old)
		}
		return strings.Replace(overlayManifest, old, new, 1)
	}
	param := func(name, value string) string {
		return replace(`"review.min_rounds" = "2"`, `"`+name+`" = "`+value+`"`)
	}
	tests := []struct {
		name     string
		manifest string
		want     []string
	}{
		{"valid", overlayManifest, nil},
		{"without params", replace("[params]\n\"review.min_rounds\" = \"2\"\n", ""), nil},
		{"only params", replace("files = [\"o.md\"]\n", ""), nil},
		{"other format", replace("format = 0", "format = 1"), []string{"over/overlay.toml:1: format must be 0"}},
		{"no format", replace("format = 0\n", ""), []string{"over/overlay.toml: format must be 0"}},
		{"unknown key", replace("[params]", "delete = [\"one\"]\n[params]"), []string{"over/overlay.toml:6: unknown key delete"}},
		{"upper case", replace("name =", "Name ="), []string{"over/overlay.toml:2: unknown key Name: write name"}},
		{"name", replace(`"extra"`, `"Extra 1"`), []string{"over/overlay.toml:2: name must be a lower-case word"}},
		{"no name", replace("name = \"extra\"\n", ""), []string{"over/overlay.toml: name must be a lower-case word"}},
		{"no process", replace("process = \"example\"\n", ""), []string{"over/overlay.toml: process is missing"}},
		{"another process", replace(`"example"`, `"other"`), []string{`over/overlay.toml:3: process is "other", but the process is example`}},
		{"nothing in it", "format = 0\nname = \"extra\"\nprocess = \"example\"\nfiles = []\n", []string{"over/overlay.toml:4: files must list at least one file"}},
		{"missing file", replace(`["o.md"]`, `["o.md", "p.md"]`), []string{"over/overlay.toml:4: p.md: the file does not exist"}},
		{"file outside", replace(`["o.md"]`, `["../o.md"]`), []string{`over/overlay.toml:4: files contains "../o.md"`}},
		{"file twice", replace(`["o.md"]`, `["o.md", "o.md"]`), []string{"over/overlay.toml:4: files lists o.md twice"}},

		{"parameter that goes down", param("days", "9"), nil},
		{"zero", param("days", "0"), nil},
		{"a number of any size", param("review.min_rounds", "99999999999999999999999999"), nil},
		{"unknown parameter", param("nope", "2"), []string{"over/overlay.toml:7: params.nope is not a parameter of the process example"}},
		{"parameter without a direction", param("free", "2"), []string{"over/overlay.toml:7: params.free cannot be changed, because process.toml does not say"}},
		{"parameter that is no number", param("word", "2"), []string{"over/overlay.toml:7: params.word cannot be changed, because its value in process.toml is no whole number"}},
		{"value that is no number", param("review.min_rounds", "many"), []string{"must be a whole number"}},
		{"value with a sign", param("days", "-1"), []string{"must be a whole number"}},
		{"value with a fraction", param("days", "1.5"), []string{"must be a whole number"}},
		{"value with a leading zero", param("days", "09"), []string{"must be a whole number"}},
		{"value of another type", replace(`= "2"`, `= 2`), []string{"over/overlay.toml:7: params.\"review.min_rounds\" has the wrong type"}},
		{"equal", param("review.min_rounds", "1"), []string{"is 1, which is not stricter than the 1 of the process; it can only go up"}},
		{"looser", param("review.min_rounds", "0"), []string{"is 0, which is not stricter than the 1 of the process; it can only go up"}},
		{"looser, down", param("days", "11"), []string{"is 11, which is not stricter than the 10 of the process; it can only go down"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadOverlay(forOverlays(t), tt.manifest, map[string]string{"o.md": "<!-- bahamas:add to=one -->\nx\n<!-- bahamas:end -->\n"})
			for i, w := range tt.want {
				if !strings.HasPrefix(w, "over/") {
					tt.want[i] = "over/overlay.toml:7: " + w
				}
			}
			expect(t, err, tt.want...)
		})
	}
	_, err := LoadOverlay(fstest.MapFS{}, "over", forOverlays(t), vocab.Builtin())
	expect(t, err, "over/overlay.toml: the file does not exist")
}

// Each text is o.md of an otherwise valid overlay.
func TestOverlayText(t *testing.T) {
	const (
		add = "<!-- bahamas:add to=one -->\n"
		end = "\n<!-- bahamas:end -->\n"
		own = "## Own\n<!-- bahamas:section id=own -->\n"
	)
	tests := []struct {
		name string
		text string
		want []string
	}{
		// Parts
		{"everything", "\n" + add + "- a {{tracker.claim}} {{ref.two}} {{ref.own}} {{param.review.min_rounds}}\n<!-- bahamas:if tags=deploys -->\n- b" + end + end + "\n" + own + "x\n\n### y\n\n" +
			"## More\n<!-- bahamas:section id=more tags=deploys optional-if-unbound needs=ci.runs -->\n" + add + "z" + end, nil},
		{"empty", "", nil},
		{"text before a part", "x\ny\n" + add + "z" + end, []string{"over/o.md:1: this is outside of the parts of the overlay"}},
		{"text after a part", add + "z" + end + "\nx", []string{"over/o.md:5: this is outside of the parts"}},
		{"code outside of a part", "```\nx\n```\n", []string{"over/o.md:1: this is outside of the parts"}},
		{"block outside of a part", "<!-- bahamas:if tags=deploys -->\n" + own + "<!-- bahamas:end -->", []string{"over/o.md:1: this is outside of the parts"}},
		{"section without its directive", own + "x\n\n## Other\ny\n", []string{"over/o.md:5: this is outside of the parts"}},
		{"heading of level 1 in a section", own + "x\n\n# Other\ny\n", []string{"over/o.md:5: this is outside of the parts"}},
		{"to an unknown section", "<!-- bahamas:add to=nope -->\nx" + end, []string{"over/o.md:1: add: the process example 1.0.0 has no section nope; it has one, two"}},
		{"to a section of its own", own + "x\n<!-- bahamas:add to=own -->\nx" + end, []string{"over/o.md:4: add: the process example 1.0.0 has no section own"}},
		{"to nothing", "<!-- bahamas:add -->\nx" + end, []string{"over/o.md:1: add: to is missing"}},
		{"to something that is no word", "<!-- bahamas:add to=One -->\nx" + end, []string{`over/o.md:1: add: the id "One" is not`, "over/o.md:1: add: the process"}},
		{"another attribute", "<!-- bahamas:add to=one tags=deploys -->\nx" + end, []string{`over/o.md:1: add: there is no attribute "tags"; there are to`}},
		{"an addition in an addition", add + add + "x" + end + end, []string{"over/o.md:2: add: cannot stand in another block"}},
		{"an addition in a block of a section", own + "<!-- bahamas:if tags=deploys -->\n" + add + "x" + end + end, []string{"over/o.md:4: add: cannot stand in another block"}},
		{"there is no directive to delete", "<!-- bahamas:remove -->", []string{"over/o.md:1: remove: there is no such directive; there are add, section"}},
		{"addition not closed", add + "x", []string{"over/o.md:1: the block that starts here is not closed"}},
		{"block not closed", add + "<!-- bahamas:if tags=deploys -->\nx" + end, []string{"over/o.md:1: the block that starts here is not closed"}},
		{"block in a section not closed", own + "<!-- bahamas:if tags=deploys -->\nx", []string{"over/o.md:3: the block that starts here is not closed"}},
		{"code not closed", add + "```\nx" + end, []string{"over/o.md:1: the block that starts here is not closed", "over/o.md:2: the code block that starts here is not closed"}},
		{"code closed with another blank", add + "```\nx\n```\u00a0" + end, []string{"over/o.md:1: the block that starts here is not closed", "over/o.md:2: the code block that starts here is not closed"}},

		// Names
		{"id of the process", "## A\n<!-- bahamas:section id=one -->\n", []string{"over/o.md:2: section: the id one is already used at src/a.md:2"}},
		{"id twice", own + "## A\n<!-- bahamas:section id=own -->\n", []string{"over/o.md:4: section: the id own is already used at over/o.md:2"}},
		{"unknown reference", add + "{{ref.nope}}" + end, []string{"over/o.md:2: {{ref.nope}}: no section has this id"}},
		{"unknown tag", add + "<!-- bahamas:if tags=nope -->\nx" + end + end, []string{"over/o.md:2: the tag nope is not in the tags of process.toml"}},
		{"unknown capability", add + "{{tracker.nope}}" + end, []string{"over/o.md:2: {{tracker.nope}}: tracker has no capability nope"}},
		{"unknown parameter", own + "{{param.nope}}", []string{"over/o.md:3: {{param.nope}}: process.toml has no such parameter"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadOverlay(forOverlays(t), overlayManifest, map[string]string{"o.md": tt.text})
			expect(t, err, tt.want...)
		})
	}
}

// Each text stands in an addition, from line 2 of o.md, and then in a section, from line 4.
func TestPartsStandAlone(t *testing.T) {
	const (
		margin  = "has to start at the left margin"
		html    = "cannot have HTML or a comment outside of code"
		span    = "a code span has to end on the line"
		link    = "cannot define a link target"
		heading = "can have a heading of level 1 or 2 only as the first line"
		under   = "makes a heading of the one above it"
		code    = "no line of a code block can be indented less"
		far     = "indented too far to start a code block"
		control = "control character"
	)
	tests := []struct {
		name string
		text string
		line int // of the text, with the defect; 0 if there is none
		want string
	}{
		// The first two examples of the plan
		{"comment that is not closed", "<!-- hidden", 1, html},
		{"indented text", "  more of the item before", 1, margin},

		{"text and lists", "a\nb\n\n- c\n  d\n\n  1. e\n     f\n1. g\n\n    code\n", 0, ""},
		{"starts with an indented item", " - a", 1, margin},
		{"starts with blank lines and is indented", "\n\n  a", 3, margin},
		{"starts with an indented code block", "  ```\n  x\n  ```", 1, margin},
		{"in a block, indented", "<!-- bahamas:if tags=deploys -->\n  a\n<!-- bahamas:end -->", 2, margin},

		{"closed comment", "a <!-- b --> c", 1, html},
		{"comment later", "a\n\n<!--\nb\n-->", 3, html},
		{"element", "a <details> b", 1, html},
		{"end of an element", "a </div>", 1, html},
		{"instruction", "<?php", 1, html},
		{"name in angle brackets", "take <ticket>", 1, html},
		{"HTML in a list item", "- a\n- <b>", 2, html},
		{"HTML as a cell", "| a |\n|---|\n| <b> |", 3, html},
		{"HTML in code", "`<ticket>` and ``a ` <b>``\n\n```\n<!--\n```", 0, ""},
		{"HTML after a code span", "`a` <b> `c`", 1, html},
		{"HTML between spans of different length", "`` a ` <b> `", 1, span},
		{"HTML after an escaped backtick", "\\`<b>`", 1, html},
		{"escaped angle bracket", "a \\<b> c", 0, ""},
		{"smaller than", "1 < 2 and a<3", 0, ""},
		{"link in angle brackets", "see <https://example.com/a?b> and <mailto:a@example.com>", 0, ""},
		{"link that takes a backtick along", "https://example.com/`a <b>`", 1, "a link has to end before"},
		{"link that takes a backslash along", "www.example.com/\\<b>", 1, "a link has to end before"},
		{"link and code", "https://example.com/ `a <b>` `https://example.com/`<https://example.com/>`<c>`", 0, ""},
		{"no link after all", "<https: b>", 1, html},
		{"code span over two lines", "a `b\n<b>` c", 1, span},
		{"backtick alone", "a ` b", 1, span},
		{"escaped backtick alone", "a \\` b", 0, ""},
		{"code span over two cells", "| a | b |\n|---|---|\n| `x | <b>` |", 3, span},
		{"code span over two cells of the header", "| `x | <b>` |\n|---|---|", 1, span},
		{"escaped bar in a cell", "| a |\n|---|\n| `x \\| <y>` |", 0, ""},
		{"HTML behind a link that only looks like a row of a table", "a\n\n---\nwww.example.com/|\\<b>", 4, "a link has to end before"},
		{"bar in a code span outside of a table", "`x | <y>`", 0, ""},

		{"link target", "[a]: https://example.com", 1, link},
		{"link target in an item", "- a\n\n  - [a]: /b", 3, link},
		{"link target in a quote", "> [a]: /b", 1, link},
		{"footnote", "[^1]: a", 1, link},
		{"link target with a name on two lines", "[a\nb]: /c", 2, link},
		{"link target with an escaped bracket", "[a\n\\[b]: /c", 2, link},
		{"link", "[a](https://example.com): b [c]: d", 1, link},
		{"link with its target", "- See [a](https://example.com): b", 0, ""},
		{"brackets in the middle", "a [b]: c", 0, ""},

		{"heading of level 3", "### a", 0, ""},
		{"heading in an item", "- # a", 1, heading},
		{"heading in a numbered item in a paragraph", "a\n2. ## b", 2, heading},
		{"heading in a quote", "> ## a", 1, heading},
		{"code block that does not belong to the item in a quote", "> - a\n     ~~~\n     <b>\n     ~~~", 2, far},
		{"heading in a code block", "```\n# a\n```", 0, ""},
		{"underlined with =", "a\n===", 2, under},
		{"underlined with -", "a\n-", 2, under},
		{"underlined, indented", "- a\n  ---", 2, under},
		{"underlined in a quote", "> a\n> ---", 2, under},
		{"underlined over a block", "a\n<!-- bahamas:if tags=deploys -->\n---\n<!-- bahamas:end -->", 3, under},
		{"line between paragraphs", "a\n\n---\n\nb", 0, ""},
		{"table", "a | b\n--- | ---\nc | d", 0, ""},

		{"code block in an item", "- a\n  ```\n  b\n\n  ```\n- c\n  - d\n    ```sh\n      e\n    ```", 0, ""},
		{"code block further in than the item", "- a\n\n     ```\n     b\n     ```", 0, ""},
		{"code that leaves its item", "- a\n  ```\n<!--\n  ```", 3, code},
		{"end of the code further in", "```\na\n    ```", 3, code},
		{"end of the code further out", "- a\n\n  ```\n  b\n```", 5, code},
		{"no code block for a code host", "a\n\n    ```\n    b\n    ```", 3, far},
		{"in a paragraph and not in an item", "a\n20. b\n    ~~~\n    c ` d\n    ~~~", 3, far},
		{"in code and not in an item", "a\n    - b\n      ~~~\n      c\n      ~~~", 3, far},
		{"in a second item", "19. a\n20. b\n    ~~~\n    c\n    ~~~", 0, ""},
		{"end of the code after a tab", "```\na\n\t```", 3, code},
		{"tab in a code block", "```\n\ta\n```", 0, ""},
		{"tab after a list marker", "a\n\n- \t[a]: /b", 3, "a tab can only stand in a code block"},

		{"escape character", "a \x1b[2K", 1, control},
		{"text in the other direction", "a \u202e b", 1, control},
		{"control character in code", "```\n\x07\n```", 2, control},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, part := range []struct {
				before, after string
				lines         int // before the text
			}{
				{"<!-- bahamas:add to=one -->\n", "\n<!-- bahamas:end -->\n", 1},
				{"## Own\n<!-- bahamas:section id=own -->\n\n", "", 3},
			} {
				if part.lines == 3 && tt.want == margin {
					continue // there the heading is at the margin
				}
				_, err := loadOverlay(forOverlays(t), overlayManifest, map[string]string{"o.md": part.before + tt.text + part.after})
				if tt.line == 0 {
					if err != nil {
						t.Errorf("rejected: %v", err)
					}
					continue
				}
				place := "over/o.md:" + strconv.Itoa(part.lines+tt.line) + ": "
				if err == nil || !strings.HasPrefix(err.Error(), place) || !strings.Contains(err.Error(), tt.want) {
					t.Errorf("got %v\nwant %s%s", err, place, tt.want)
				}
			}
		})
	}
}

// In a compiled text, where nothing has looked for the end of code blocks before.
func TestCodeClosedWithAnotherBlank(t *testing.T) {
	var got []string
	StandsAlone([]string{"```", "a", "```\u00a0"}, false, func(i int, defect string) {
		got = append(got, strconv.Itoa(i)+": "+defect)
	})
	if len(got) != 1 || !strings.HasPrefix(got[0], "0: ") || !strings.Contains(got[0], "is not closed in this part") {
		t.Errorf("got %q", got)
	}
}

// Overlays come with a source of somebody else, so a long line must not stop every check that reads it.
func TestLongLine(t *testing.T) {
	for _, s := range []string{"www.", "`a` ", "<a:b> ", "<a ", "| ", "- ", "> ", "[a", "\\<"} {
		text := strings.Repeat(s, 1<<18/len(s))
		StandsAlone([]string{text, "|---|", text}, false, func(int, string) {})
	}
}

func TestSeveralOverlays(t *testing.T) {
	p := forOverlays(t)
	overlay := func(name, params, text string) *Overlay {
		t.Helper()
		o, err := loadOverlay(p, "format = 0\nname = \""+name+"\"\nprocess = \"example\"\nfiles = [\"o.md\"]\n[params]\n"+params, map[string]string{"o.md": text})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	const text = "<!-- bahamas:add to=one -->\n%\n<!-- bahamas:end -->\n## %\n<!-- bahamas:section id=% -->\n"
	a := overlay("a", "days = \"5\"\n\"review.min_rounds\" = \"3\"", strings.ReplaceAll(text, "%", "a"))
	b := overlay("b", "days = \"7\"\n\"review.min_rounds\" = \"12\"", strings.ReplaceAll(text, "%", "b"))
	for _, order := range [][]*Overlay{{a, b}, {b, a}} {
		with, err := p.With(order)
		if err != nil {
			t.Fatal(err)
		}
		if days, rounds := with.Params["days"].Value, with.Params["review.min_rounds"].Value; days != "5" || rounds != "12" {
			t.Errorf("the stricter values do not win: %s, %s", days, rounds)
		}
		if with.Additions["one"][0] != a.Parts[0] || with.Additions["one"][1] != b.Parts[0] || with.Sections[0].ID != "a" || with.Sections[1].ID != "b" {
			t.Error("the overlays are not in the order of their names")
		}
	}
	if p.Params["days"].Value != "10" || p.Additions != nil {
		t.Error("the process itself changed")
	}
	if same, err := p.With(nil); same != p || err != nil {
		t.Errorf("without overlays: %v, %v", same, err)
	}

	_, err := p.With([]*Overlay{a, overlay("a", "", "")})
	expect(t, err, "over/overlay.toml: has the same name, a")
	_, err = p.With([]*Overlay{a, overlay("c", "", "## A\n<!-- bahamas:section id=a -->\n")})
	expect(t, err, "over/o.md:2: section: the id a is already used at over/o.md:5")
}

// The example in the reference is one that Bahamas reads.
func TestReferenceOverlay(t *testing.T) {
	data, err := os.ReadFile("../../docs/reference/overlays.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?ms)^```(toml|markdown)\n(.*?)^```$").FindAllStringSubmatch(strings.ReplaceAll(string(data), "\r\n", "\n"), -1)
	if len(blocks) != 2 {
		t.Fatalf("the reference has %d examples, want 2", len(blocks))
	}
	p, err := load(validManifest, map[string]string{"a.md": "## A\n<!-- bahamas:section id=lifecycle -->\n"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadOverlay(p, blocks[0][2], map[string]string{"roadmap.md": blocks[1][2]}); err != nil {
		t.Error(err)
	}
}
