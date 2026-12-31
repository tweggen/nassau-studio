package binding

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/vocab"
)

func TestSteps(t *testing.T) {
	doc := strings.NewReplacer("[bind]", "notes = \"builtin:bare\"\n[bind]", `knowledge = "unavailable"`, "knowledge = \"notes\"\ndeployment = \"unavailable\"\n\"ci.runs\" = \"unavailable\"").Replace(validBinding)
	b, err := load(t, doc, map[string]string{"notes.file": "N.md"})
	if err != nil {
		t.Fatal(err)
	}
	from := map[ParamSource]string{FromDefault: "default", FromBinding: "binding", FromOverride: "override"}
	for text, want := range map[string][]string{
		"{{tracker.claim ticket=7}}": {"tracker.claim: row tracker, mine is tool; repo from binding"},
		"{{tracker.next}}":           {"tracker.next: row tracker.next, host is host;"},
		"{{tracker.name}}":           {"tracker: row tracker, mine is tool; host from default"},
		"{{tracker.note.shaping}}": {"tracker: row tracker, mine is tool;", "codehost: row codehost, host is host;",
			"codehost.merge_state: row codehost, host is host;"},
		"{{workspace.remove_worktree}}": {"workspace.remove_worktree: row , git is git; worktree from default"},
		`{{knowledge.record_convention text="t" authority=stated polarity=requires}}`: {
			"knowledge.record_convention: row knowledge, notes is bare; file from override; without polarity, text"},
		"{{deployment.live_revision else \"x\"}}": {"deployment.live_revision: row deployment, unavailable"},
		"{{ci.name else \"x\"}}":                  nil,
	} {
		parts, err := syntax.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		ph := parts[1].Placeholder
		if err := ph.ResolveGroup(vocab.Builtin(), ""); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range b.Steps(ph) {
			line := fmt.Sprintf("%s: row %s, unavailable", s.About, s.Row)
			if s.Adapter != nil {
				line = fmt.Sprintf("%s: row %s, %s is %s;", s.About, s.Row, s.Alias, s.Adapter.Name)
				for _, p := range s.Params {
					line += " " + p.Name + " from " + from[p.From]
				}
			}
			if len(s.Drops) > 0 {
				line += "; without " + strings.Join(s.Drops, ", ")
			}
			got = append(got, line)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\ngot  %q\nwant %q", text, got, want)
		}
	}
}
