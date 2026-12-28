package vocab

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write docs/reference/vocabulary.md")

// The page is generated, so it cannot say anything else than the vocabulary in the binary.
func TestReferenceIsCurrent(t *testing.T) {
	name := filepath.Join("..", "..", "docs", "reference", "vocabulary.md")
	want := reference(Builtin())
	if *update {
		if err := os.WriteFile(name, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(got), "\r\n", "\n") != want {
		t.Error("docs/reference/vocabulary.md is not current; run: go test ./internal/vocab -update")
	}
}

func reference(v *Vocabulary) string {
	var b strings.Builder
	b.WriteString(`<!-- Generated from internal/vocab/vocabulary.toml. Do not edit; run: go test ./internal/vocab -update -->

# The vocabulary

**Format 0.** It may change until version 1 is declared.

These are the capabilities that a [process](process-source.md) can name and an [adapter](adapters.md) can provide. A
process writes ` + "`{{tracker.claim ticket=12}}`" + ` for a capability, ` + "`{{tracker.name}}`" + ` for the name of the tool and
` + "`{{tracker.claim.note.holder}}`" + ` for a note.

- An argument takes any text unless its values are listed. All arguments are optional unless marked as required.
- A note says how the tool behaves. It is one or more complete sentences, and an adapter leaves out what does not apply.
  In ` + "`adapter.toml`" + ` its key is the last word, such as ` + "`holder`" + `.
- A new note key is a minor change of the vocabulary. A capability or an argument that is added, removed or changed is a
  major one.
`)
	for _, name := range slices.Sorted(maps.Keys(v.Groups)) {
		g := v.Groups[name]
		fmt.Fprintf(&b, "\n## `%s`\n\n%s\n", name, g.About)
		notes(&b, "Notes about the tool", name, g.Notes)
		for _, short := range slices.Sorted(maps.Keys(g.Capabilities)) {
			c := g.Capabilities[short]
			fmt.Fprintf(&b, "\n### `%s.%s`\n\n%s\n", name, short, c.About)
			if len(c.Args) > 0 {
				b.WriteString("\n| Argument | Values |\n|---|---|\n")
			}
			for _, arg := range slices.Sorted(maps.Keys(c.Args)) {
				values := "any text"
				if permitted := c.Args[arg]; len(permitted) > 0 {
					values = "`" + strings.Join(permitted, "`, `") + "`"
				}
				if slices.Contains(c.Required, arg) {
					values += "; required"
				}
				fmt.Fprintf(&b, "| `%s` | %s |\n", arg, values)
			}
			notes(&b, "Notes", name+"."+short, c.Notes)
		}
	}
	b.WriteString("\n## Roles\n\nA process writes `{{roles.reviewer}}`. The wording comes from the process or the binding, not from an adapter.\n\n| Role | Meaning |\n|---|---|\n")
	for _, role := range slices.Sorted(maps.Keys(v.Roles)) {
		fmt.Fprintf(&b, "| `%s` | %s |\n", role, v.Roles[role])
	}
	return b.String()
}

func notes(b *strings.Builder, title, prefix string, notes map[string]string) {
	if len(notes) == 0 {
		return
	}
	fmt.Fprintf(b, "\n| %s | Says |\n|---|---|\n", title)
	for _, key := range slices.Sorted(maps.Keys(notes)) {
		fmt.Fprintf(b, "| `%s.note.%s` | %s |\n", prefix, key, notes[key])
	}
}
