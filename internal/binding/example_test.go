package binding

import (
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/compile"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/vocab"
)

var update = flag.Bool("update", false, "write the expected output of the example")

const examples = "../../examples/"

func compileExample(t *testing.T, binding string) string {
	t.Helper()
	v := vocab.Builtin()
	p, err := source.Load(os.DirFS(examples+"process"), "process", v)
	if err != nil {
		t.Fatal(err)
	}
	b, err := read("b.toml", examples+"bindings", []byte(binding), nil, v)
	if err != nil {
		t.Fatal(err)
	}
	result, err := compile.Compile(p, b.For("claude-md"), []string{"website", "translations"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) > 0 {
		t.Errorf("warnings:\n%v", result.Warnings)
	}
	return result.Text
}

func exampleBinding(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(examples + "bindings/" + name + ".toml")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// To accept a change of the output, run: go test ./internal/binding -run TestExample -update
func TestExample(t *testing.T) {
	for _, name := range []string{"bare", "files"} {
		t.Run(name, func(t *testing.T) {
			got := compileExample(t, exampleBinding(t, name))
			file := "testdata/example-" + name + ".md"
			if *update {
				if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("the output differs from %s:\n%s", file, got)
			}
		})
	}
}

func TestExampleUsesEveryFeature(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile(examples + "process/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	first, second := read("process.md"), read("releases.md")
	text := first + "\n" + second
	for name, pattern := range map[string]string{
		"call":                        `\{\{tracker\.next\}\}`,
		"call with a bare value":      `\{\{\w+\.\w+ state=review\}\}`,
		"call with a quoted value":    `\{\{\w+\.\w+ \w+="[^"]* [^"]*"\}\}`,
		"escaped quote":               `="[^"]*\\"`,
		"group name":                  `\{\{\w+\.name\}\}`,
		"note of a capability":        `\{\{\w+\.\w+\.note\.\w+\}\}`,
		"note of a group":             `\{\{\w+\.note\.[a-w]\w+\}\}`,
		"private note":                `\.note\.x_\w+\}\}`,
		"role":                        `\{\{roles\.\w+\}\}`,
		"parameter":                   `\{\{param\.[\w.]+\}\}`,
		"reference":                   `\{\{ref\.\w+\}\}`,
		"else":                        ` else "[^"]+"\}\}`,
		"empty else":                  ` else ""\}\}`,
		"literal braces":              `\\\{\{`,
		"if":                          `<!-- bahamas:if tags="`,
		"optional block":              `<!-- bahamas:optional-if-unbound -->`,
		"optional block with needs":   `<!-- bahamas:optional-if-unbound needs="`,
		"list of tags":                `tags="\w+, \w+"`,
		"list of capabilities":        `needs="[\w.]+, [\w.]+"`,
		"list with ten items":         `(?m)(^1\. .*\n){9}1\. .*\n   `,
		"indented directive":          `(?m)^ +<!-- bahamas:`,
		"nested blocks":               `(?s)bahamas:if [^>]*-->[^<]*<!-- bahamas:optional`,
		"section":                     `(?m)^## .*\n<!-- bahamas:section id=\w+ -->`,
		"optional section":            `section id=\w+ optional-if-unbound -->`,
		"section with tags":           `section id=\w+ tags="`,
		"section with needs":          `section [^>]*optional-if-unbound needs="`,
		"heading without a number":    `(?m)^## .*\n\n`,
		"numbered list":               `(?m)^1\. `,
		"nested numbered list":        `(?m)^ +1\. `,
		"placeholder in a code block": "(?s)```\n[^`]*\\{\\{tracker\\.name\\}\\}[^`]*```",
		"placeholder in a table":      `(?m)^\|.*\{\{`,
		"line with a note only":       `(?m)^ *\{\{[\w.]+\.note\.\w+\}\}$`,
	} {
		if !regexp.MustCompile(pattern).MatchString(text) {
			t.Errorf("the example has no %s", name)
		}
	}
	manifest := read("process.toml")
	for _, key := range []string{"format", "name", "version", "title", "output", "files", "tags", "owner", "coordinator", "implementer", "reviewer", "value", "tightens"} {
		if !regexp.MustCompile(`(?m)^` + key + ` = `).MatchString(manifest) {
			t.Errorf("the example's process.toml has no %s", key)
		}
	}
}

// Pointing a row at another adapter changes the lines that use it and no others.
func TestRebinding(t *testing.T) {
	bare := exampleBinding(t, "bare")
	withFiles := strings.Replace(bare, "[bind]", "files = \"../adapters/files\"\n\n[bind]", 1)
	tests := []struct {
		name, old, new string
		removed, added string // every changed line matches these
		lines          int    // how many are removed
	}{
		{"capability row", "[params.github]", "\"tracker.next\" = \"files\"\n[params.github]",
			`gh issue list`, `take the lowest number in`, 1},
		// The example adapter provides neither link nor release, so these stay where they were.
		{"group row", `tracker = "github"`, "tracker = \"files\"\n\"tracker.link\" = \"github\"\n\"tracker.release\" = \"github\"",
			`gh issue|GitHub Issues`, "`tickets/", 10},
	}
	before := compileExample(t, bare)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Count(withFiles, tt.old) != 1 {
				t.Fatalf("%q is not in the binding once", tt.old)
			}
			after := compileExample(t, strings.Replace(withFiles, tt.old, tt.new, 1))
			removed, added := without(before, after), without(after, before)
			if len(removed) != tt.lines {
				t.Errorf("%d lines are gone, want %d:\n%s", len(removed), tt.lines, strings.Join(removed, "\n"))
			}
			for _, line := range removed {
				if !regexp.MustCompile(tt.removed).MatchString(line) {
					t.Errorf("this line did not use the row but is gone: %s", line)
				}
			}
			for _, line := range added {
				if !regexp.MustCompile(tt.added).MatchString(line) {
					t.Errorf("this line does not use the row but is new: %s", line)
				}
			}
		})
	}
}

// without returns the lines of a that are not in b.
func without(a, b string) []string {
	in := map[string]bool{}
	for _, line := range strings.Split(b, "\n") {
		in[line] = true
	}
	var lines []string
	for _, line := range strings.Split(a, "\n") {
		if !in[line] {
			lines = append(lines, line)
		}
	}
	return lines
}
