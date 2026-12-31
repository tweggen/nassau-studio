package compile

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/source"
)

func TestOrigin(t *testing.T) {
	const deploysOptional = `<!-- bahamas:optional-if-unbound needs="tracker.claim" -->`
	tests := []struct {
		name    string
		process string
		overlay string
		tags    []string
		lines   []string // file, line, section and what decides about it; empty for a blank line
		leftOut []string // the lines and the reason
	}{
		{"what decides", doc("a", ifDeploys, deploysOptional, "b {{tracker.set_state state=done}} {{knowledge.brief else \"x\"}} {{tracker.name}} {{tracker.note.x_gap}}", end, "c", end), "", []string{"deploys"},
			[]string{"p.md:1 §0", "p.md:4 §0 tag deploys, tracker.claim, tracker.set_state, tracker.name", "p.md:6 §0 tag deploys"}, nil},
		{"an inner optional part decides only about itself", doc(optional, "{{tracker.claim}}", optional, "{{knowledge.ask}}", end, end), "", nil,
			[]string{"p.md:2 §0 tracker.claim", "p.md:4 §0 tracker.claim, knowledge.ask"}, nil},
		{"the same on two levels", doc(ifDeploys, optional, "{{tracker.claim}}", ifDeploys, deploysOptional, "b", end, end, end, end), "", []string{"deploys"},
			[]string{"p.md:3 §0 tag deploys, tracker.claim", "p.md:6 §0 tag deploys, tracker.claim"}, nil},
		{"sections, and blank lines", doc("# T", "", "", secA, "", "```", "", "```", secB, "b"), "", nil,
			[]string{"p.md:1 §0", "", "p.md:4 §1 a", "", "p.md:7 §1 a", "p.md:8 §1 a", "p.md:9 §1 a", "p.md:10 §2 b", "p.md:12 §2 b"}, nil},
		{"an addition depends on its section", doc("## A\n<!-- bahamas:section id=a optional-if-unbound -->", "{{tracker.claim}}"), doc(toA, ifDeploys, "x", end, end), []string{"deploys"},
			[]string{"p.md:1 §1 a tracker.claim", "p.md:3 §1 a tracker.claim", "", "o.md:3 §1 a tracker.claim, tag deploys"}, nil},
		{"several tags", doc("a", `<!-- bahamas:if tags="deploys, has-plans" -->`, "b", "", "c", end), "", nil,
			[]string{"p.md:1 §0"}, []string{"p.md:3 p.md:5: tags not set: deploys, has-plans"}},
		{"only what is unavailable is a reason", doc("a", optional, "{{tracker.claim}} {{knowledge.brief}} {{tracker.name}}", end), "", nil,
			[]string{"p.md:1 §0"}, []string{"p.md:3: unavailable: knowledge.brief"}},
		{"what was left out in a part that is left out", doc("a", optional, ifDeploys, "b", end, "{{tracker.note.fallback}}", "{{knowledge.brief}}", end), "", nil,
			[]string{"p.md:1 §0"}, []string{"p.md:4 p.md:6 p.md:7: unavailable: knowledge.brief"}},
		{"additions go with their section", doc("a", `<!-- bahamas:optional-if-unbound needs="knowledge.brief" -->`, secA, "b", end),
			doc(toA, ifDeploys, "x", end, "y", end, "", secX, "z"), nil,
			[]string{"p.md:1 §0", "", "o.md:8 §1 x", "o.md:10 §1 x"},
			[]string{"p.md:3 p.md:5: unavailable: knowledge.brief", "o.md:3 o.md:5: the section a is left out"}},
		{"additions go with a section that a tag drops", doc("a", ifDeploys, secA, end), doc(toA, "x", end), nil,
			[]string{"p.md:1 §0"}, []string{"p.md:3: tags not set: deploys", "o.md:2: the section a is left out"}},
		{"a line of nothing", doc("a", "{{tracker.note.fallback}} {{knowledge.brief else \"\"}}", "{{knowledge.brief else \" \"}}", "b"), "", nil,
			[]string{"p.md:1 §0", "", "p.md:4 §0"},
			[]string{"p.md:2: nothing replaces {{tracker.note.fallback}} and {{knowledge.brief}}", "p.md:3: nothing replaces {{knowledge.brief}}"}},
		{"a part without text", doc("a", ifDeploys, "", end), "", nil, []string{"p.md:1 §0"}, nil},
	}
	place := func(l *source.Line) string {
		_, file, _ := strings.Cut(l.Pos.String(), "/")
		return file
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var overlays []string
			if tt.overlay != "" {
				overlays = append(overlays, tt.overlay)
			}
			p := overlaid(t, tt.process, overlays...)
			result, err := Compile(p, binding(), tt.tags)
			if err != nil {
				t.Fatal(err)
			}
			var lines, leftOut []string
			for _, l := range result.Origin.Lines {
				if l.Source == nil {
					lines = append(lines, "")
					continue
				}
				s := fmt.Sprintf("%s §%d %s %s", place(l.Source), l.Number, l.Section, strings.Join(l.OnlyIf, ", "))
				lines = append(lines, strings.Join(strings.Fields(s), " "))
			}
			for _, l := range result.Origin.LeftOut {
				var places []string
				for _, line := range l.Lines {
					places = append(places, place(line))
				}
				leftOut = append(leftOut, strings.Join(places, " ")+": "+l.Reason)
			}
			if !slices.Equal(lines, tt.lines) {
				t.Errorf("lines are\n%q\nwant\n%q", lines, tt.lines)
			}
			if !slices.Equal(leftOut, tt.leftOut) {
				t.Errorf("left out are\n%q\nwant\n%q", leftOut, tt.leftOut)
			}
			if n := strings.Count(result.Text, "\n"); n != len(lines) {
				t.Errorf("%d lines have an origin, but the text has %d", len(lines), n)
			}
		})
	}
}
