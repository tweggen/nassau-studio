package source

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/vocab"
)

const validManifest = `format = 0
name = "example"
version = "1.0.0"
title = "Example"
output = "EXAMPLE.md"
files = ["a.md"]
tags = ["deploys", "has-plans"]

[roles]
reviewer = "a fresh session"

[params."review.min_rounds"]
value = "1"
tightens = "up"
`

const profiles = `[profiles.service]
about = "Something runs."
tags = ["deploys"]

[profiles.library]
about = "Nothing is deployed."
tags = []
`

func load(manifest string, files map[string]string) (*Process, error) {
	fsys := fstest.MapFS{ManifestName: {Data: []byte(manifest)}}
	for name, text := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return Load(fsys, "src", vocab.Builtin())
}

// expect compares the problems with want, which has one "place: part of the message" per line.
func expect(t *testing.T, err error, want ...string) {
	t.Helper()
	var problems diag.Problems
	if err != nil && !errors.As(err, &problems) {
		t.Fatalf("the error has no positions: %v", err)
	}
	if len(problems) != len(want) {
		t.Errorf("%d problems, want %d:\n%v", len(problems), len(want), err)
		return
	}
	for i, p := range problems {
		place, message, _ := strings.Cut(want[i], ": ")
		if p.Pos.String() != place || !strings.Contains(p.Message, message) {
			t.Errorf("problem %d is\n  %s\nwant\n  %s", i+1, p.Error(), want[i])
		}
	}
}

// The time grew with the square of the number of problems: these took 13 seconds.
func TestManyProblems(t *testing.T) {
	const n = 100_000
	start := time.Now()
	_, err := load(validManifest, map[string]string{"a.md": strings.Repeat("{{tracker.nope}}\n", n)})
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("reading took %s", took)
	}
	var problems diag.Problems
	if !errors.As(err, &problems) || len(problems) != n {
		t.Errorf("%d problems, want %d", len(problems), n)
	}
}

func TestManifest(t *testing.T) {
	replace := func(old, new string) string {
		if strings.Count(validManifest, old) != 1 {
			panic(old)
		}
		return strings.Replace(validManifest, old, new, 1)
	}
	tests := []struct {
		name     string
		manifest string
		want     []string
	}{
		{"valid", validManifest, nil},
		{"pre-release version", replace("1.0.0", "1.0.0-rc.1"), nil},
		{"tightens left out", replace("tightens = \"up\"\n", ""), nil},
		{"other format", replace("format = 0", "format = 1\nfuture = 2"), []string{"src/process.toml:1: format must be 0"}},
		{"format as text", replace("format = 0", "format = \"0\""), []string{"src/process.toml:1: format must be 0"}},
		{"byte order mark", "\ufeff" + validManifest, nil},
		{"no format", replace("format = 0\n", ""), []string{"src/process.toml: format must be 0"}},
		{"unknown key", replace(`value = "1"`, "value = \"1\"\nnope = 1"), []string{"src/process.toml:14: unknown key params.\"review.min_rounds\".nope"}},
		{"key that only Bahamas sets", replace(`value = "1"`, "value = \"1\"\noverlay = \"x\"\n\"-\" = \"x\""), []string{"src/process.toml:14: unknown key params.\"review.min_rounds\".overlay", "src/process.toml:15: unknown key params.\"review.min_rounds\".-"}},
		{"wrong type", replace(`value = "1"`, "value = 1"), []string{"src/process.toml:13: params.\"review.min_rounds\".value has the wrong type: integer"}},
		{"not TOML", replace(`"Example"`, `"Example`), []string{"src/process.toml:4: "}},
		{"name", replace(`"example"`, `"Example 1"`), []string{"src/process.toml:2: name must be"}},
		{"version", replace("1.0.0", "1.0"), []string{"src/process.toml:3: version must be"}},
		{"no title", replace("title = \"Example\"\n", ""), []string{"src/process.toml: title is missing"}},
		{"title with a line break", replace(`"Example"`, `"a\nb"`), []string{"src/process.toml:4: title contains a line break"}},
		{"output with a directory", replace("EXAMPLE.md", "docs/EXAMPLE.md"), []string{"src/process.toml:5: output must be a file name"}},
		{"output not Markdown", replace("EXAMPLE.md", "EXAMPLE.txt"), []string{"src/process.toml:5: output must be a file name"}},
		{"output of the repository", replace("EXAMPLE.md", "Claude.md"), []string{"src/process.toml:5: output cannot be Claude.md"}},
		{"no files", replace(`["a.md"]`, `[]`), []string{"src/process.toml:6: files must list at least one"}},
		{"missing file", replace(`["a.md"]`, `["a.md", "b.md"]`), []string{"src/process.toml:6: b.md: the file does not exist"}},
		{"file outside", replace(`["a.md"]`, `["../a.md"]`), []string{"src/process.toml:6: files contains \"../a.md\""}},
		{"file with backslash", replace(`["a.md"]`, `['x\a.md']`), []string{"src/process.toml:6: files contains"}},
		{"file that is not Markdown", replace(`["a.md"]`, `["process.toml"]`), []string{"src/process.toml:6: files contains"}},
		{"file twice", replace(`["a.md"]`, `["a.md", "a.md"]`), []string{"src/process.toml:6: files lists a.md twice"}},
		{"tag not a word", replace(`"deploys"`, `"Deploys"`), []string{"src/process.toml:7: tags contains \"Deploys\""}},
		{"tag twice", replace(`"has-plans"`, `"deploys"`), []string{"src/process.toml:7: tags lists deploys twice"}},
		{"unknown role", replace("reviewer =", "judge ="), []string{"src/process.toml:10: roles.judge is not a role"}},
		{"empty role", replace(`"a fresh session"`, `""`), []string{"src/process.toml:10: roles.reviewer is empty"}},
		{"role with a line break", replace(`"a fresh session"`, `"a\nb"`), []string{"src/process.toml:10: roles.reviewer contains a line break"}},
		{"role with a placeholder", replace(`"a fresh session"`, `"{{tracker.name}}"`), []string{"src/process.toml:10: roles.reviewer contains {{"}},
		{"parameter name", replace(`"review.min_rounds"`, `"Review"`), []string{"src/process.toml:12: params.Review must have a name"}},
		{"parameter without value", replace("value = \"1\"\n", ""), []string{"src/process.toml:12: params.\"review.min_rounds\".value is missing"}},
		{"parameter with a line break", replace(`value = "1"`, `value = "1\n"`), []string{"src/process.toml:13: params.\"review.min_rounds\".value contains a line break"}},
		{"profiles", validManifest + profiles, nil},
		{"profile without tags", validManifest + "[profiles.a]\nabout = \"A\"\n", nil},
		{"profile without about", validManifest + "[profiles.a]\ntags = []\n", []string{"src/process.toml:15: profiles.a.about is missing"}},
		{"profile with an about of two lines", validManifest + "[profiles.a]\nabout = \"a\\nb\"\n", []string{"src/process.toml:16: profiles.a.about contains a line break"}},
		{"profile with a blank about", validManifest + "[profiles.a]\nabout = \" \"\n", []string{"src/process.toml:16: profiles.a.about is blank"}},
		{"profile with an unknown tag", validManifest + "[profiles.a]\nabout = \"A\"\ntags = [\"nope\"]\n", []string{"src/process.toml:17: profiles.a.tags contains \"nope\", which is not in the tags"}},
		{"profile with a tag twice", validManifest + "[profiles.a]\nabout = \"A\"\ntags = [\"deploys\", \"deploys\"]\n", []string{"src/process.toml:17: profiles.a.tags lists deploys twice"}},
		{"profile not named with a word", validManifest + "[profiles.A]\nabout = \"A\"\n", []string{"src/process.toml:15: profiles.A must be named with a lower-case word"}},
		{"unknown key in a profile", validManifest + "[profiles.a]\nabout = \"A\"\nsuites = 1\n", []string{"src/process.toml:17: unknown key profiles.a.suites"}},
		{"tightens", replace(`"up"`, `"more"`), []string{"src/process.toml:14: params.\"review.min_rounds\".tightens must be"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := load(tt.manifest, map[string]string{"a.md": "Text.\n"})
			expect(t, err, tt.want...)
		})
	}
}

func TestNoManifest(t *testing.T) {
	_, err := Load(fstest.MapFS{}, "src", vocab.Builtin())
	expect(t, err, "src/process.toml: the file does not exist")
}

// Each text is a.md of an otherwise valid source.
func TestText(t *testing.T) {
	const section = "## One\n<!-- bahamas:section id=one -->\n"
	tests := []struct {
		name string
		text string
		want []string
	}{
		// Placeholders
		{"call", "{{tracker.claim}}", nil},
		{"arguments", `{{tracker.set_state state=review ticket="ABC 1"}}`, nil},
		{"all characters of a bare value", "{{tracker.claim branch=aZ0._/-}}", nil},
		{"blanks inside the braces", "{{ tracker.set_state \t state=review  else  \"x\" }}", nil},
		{"escapes", `{{tracker.claim ticket="a \"b\" \\ }} c"}}`, nil},
		{"literal braces", `\{{not a placeholder`, nil},
		{"closing braces alone", "}} is text", nil},
		{"else empty", `{{tracker.claim else ""}}`, nil},
		{"every kind", section + `{{tracker.name}} {{tracker.note.fallback}} {{tracker.set_state.note.merge_guard else "x"}} ` +
			`{{roles.owner}} {{param.review.min_rounds}} {{ref.one}}`, nil},
		{"private notes", "{{tracker.note.x_a}} {{tracker.claim.note.x_b}}", nil},
		{"in a code block", "```\n{{nope}}\n```", []string{"src/a.md:2: {{nope}}: unknown name"}},
		{"two on a line", "{{nope}} {{nope.a}}", []string{"src/a.md:1: {{nope}}: unknown name", "src/a.md:1: {{nope.a}}: unknown name"}},

		{"not closed", "a {{tracker.claim", []string{"src/a.md:1: }} is missing on this line"}},
		{"over two lines", "{{tracker.claim\n}}", []string{"src/a.md:1: }} is missing on this line"}},
		{"broken after a wrong name", "{{nope}} {{tracker.claim", []string{"src/a.md:1: }} is missing on this line", "src/a.md:1: {{nope}}: unknown name"}},
		{"no name", "{{}}", []string{"src/a.md:1: the name is missing"}},
		{"upper case", "{{Tracker.claim}}", []string{"src/a.md:1: lower-case words"}},
		{"name is an argument", "{{a=b}}", []string{"src/a.md:1: it has to start with a name"}},
		{"three braces", "{{{tracker.claim}}}", []string{"src/a.md:1: unexpected \"{tracker.cla…\""}},
		{"other character in a bare value", "{{tracker.claim ticket=a#1}}", []string{"src/a.md:1: a blank is missing before \"#1}}\""}},
		{"blank around the equals sign", "{{tracker.claim ticket= a}}", []string{"src/a.md:1: ticket= has no value"}},
		{"no blank between parts", `{{tracker.claim ticket="a"branch=b}}`, []string{"src/a.md:1: a blank is missing before"}},
		{"quote not closed", `{{tracker.claim ticket="a}}`, []string{"src/a.md:1: a quote is not closed"}},
		{"other escape", `{{tracker.claim ticket="a\n"}}`, []string{"src/a.md:1: inside quotes"}},
		{"placeholder in quotes", `{{tracker.claim else "{{tracker.name}}"}}`, []string{"src/a.md:1: a quoted text cannot contain {{"}},
		{"word", "{{tracker.claim now}}", []string{"src/a.md:1: \"now\" is neither key=value nor else"}},
		{"argument twice", "{{tracker.claim ticket=a ticket=b}}", []string{"src/a.md:1: ticket is given twice"}},
		{"empty argument", `{{tracker.claim ticket=""}}`, []string{"src/a.md:1: ticket is empty"}},
		{"else without quotes", "{{tracker.claim else x}}", []string{"src/a.md:1: else must be followed by one quoted text"}},
		{"else without text", "{{tracker.claim else}}", []string{"src/a.md:1: else must be followed by one quoted text"}},
		{"else not at the end", `{{tracker.claim else "x" ticket=a}}`, []string{"src/a.md:1: else must be followed by one quoted text"}},

		// Names
		{"unknown group", "{{chat.post}}", []string{"src/a.md:1: unknown name; a placeholder starts with"}},
		{"group alone", "{{tracker}}", []string{"src/a.md:1: unknown name; after a group stands"}},
		{"unknown capability", "{{tracker.clam}}", []string{"src/a.md:1: tracker has no capability clam"}},
		{"unknown note", "{{tracker.note.nope}}", []string{"src/a.md:1: tracker has no note nope; it has fallback, shaping"}},
		{"note of the wrong capability", "{{tracker.next.note.merge_guard}}", []string{"src/a.md:1: tracker.next has no note merge_guard; it has none"}},
		{"unknown argument", "{{tracker.claim pr=1}}", []string{"src/a.md:1: there is no argument pr; there are branch, ticket"}},
		{"argument not taken", "{{tracker.next pr=1}}", []string{"src/a.md:1: there is no argument pr; there are none"}},
		{"value not permitted", "{{tracker.set_state state=merged}}", []string{"src/a.md:1: state cannot be \"merged\"; it can be in_progress, review, done, blocked"}},
		{"required argument", "{{tracker.set_state ticket=a}}", []string{"src/a.md:1: the argument state is missing"}},
		{"argument for a name", "{{tracker.name a=b}}", []string{"src/a.md:1: only a capability takes arguments"}},
		{"argument for a note", "{{tracker.note.fallback a=b}}", []string{"src/a.md:1: only a capability takes arguments"}},
		{"unknown role", "{{roles.judge}}", []string{"src/a.md:1: there is no such role"}},
		{"unknown parameter", "{{param.nope}}", []string{"src/a.md:1: process.toml has no such parameter"}},
		{"unknown section", "{{ref.nope}}", []string{"src/a.md:1: no section has this id"}},
		{"else for a role", `{{roles.owner else "x"}}`, []string{"src/a.md:1: else has no effect here"}},
		{"adapter's argument", "{{arg.ticket}}", []string{"src/a.md:1: arguments can only be used in an adapter"}},
		{"checked also where a tag drops it", "<!-- bahamas:if tags=deploys -->\n{{tracker.clam}}\n<!-- bahamas:end -->", []string{"src/a.md:2: no capability clam"}},

		// Directives
		{"blocks", "<!-- bahamas:if tags=\"deploys, has-plans\" -->\n  <!--bahamas:optional-if-unbound needs=\"tracker.claim, ci.runs\"-->\nx\n <!-- bahamas:end -->  \n<!-- bahamas:end -->", nil},
		{"no blank before the end", "<!--bahamas:if tags=deploys-->\n<!--bahamas:end-->", nil},
		{"section with everything", "## A\n<!-- bahamas:section id=a-1 tags=deploys optional-if-unbound needs=tracker.claim -->", nil},
		{"other comment", "<!-- a comment -->", nil},
		{"in a code block", "```\n<!-- bahamas:nope -->\n```", nil},
		{"optional without needs", "<!-- bahamas:optional-if-unbound -->\nx\n<!-- bahamas:end -->", nil},
		{"list without quotes", "<!-- bahamas:if tags=deploys,has-plans -->\n<!-- bahamas:end -->", []string{"src/a.md:1: a blank is missing before \",has-plans -…\""}},
		{"addition", "## A\n<!-- bahamas:section id=a -->\n<!-- bahamas:add to=a -->\nx\n<!-- bahamas:end -->", []string{"src/a.md:3: add: belongs in an overlay"}},
		{"unknown directive", "<!-- bahamas:when -->", []string{"src/a.md:1: when: there is no such directive"}},
		{"no directive name", "<!-- bahamas: -->", []string{"src/a.md:1: its name is missing"}},
		{"upper case directive", "<!-- Bahamas:end -->", []string{"src/a.md:1: a comment cannot start with the word bahamas"}},
		{"blank before the colon", "<!-- bahamas :end -->", []string{"src/a.md:1: a comment cannot start with the word bahamas"}},
		{"no colon", "<!-- bahamas end -->", []string{"src/a.md:1: a comment cannot start with the word bahamas"}},
		{"other word", "<!-- bahamasian -->", nil},
		{"text before", "x <!-- bahamas:end -->", []string{"src/a.md:1: own line"}},
		{"text after", "<!-- bahamas:end --> x", []string{"src/a.md:1: own line"}},
		{"over two lines", "<!-- bahamas:end\n-->", []string{"src/a.md:1: --> is missing on this line"}},
		{"not closed", "<!-- bahamas:if tags=deploys -->\nx", []string{"src/a.md:1: the block that starts here is not closed"}},
		{"surplus end", "x\n<!-- bahamas:end -->", []string{"src/a.md:2: end: there is no open block"}},
		{"end with attribute", "<!-- bahamas:if tags=deploys -->\n<!-- bahamas:end if -->", []string{"src/a.md:2: end: takes no attributes"}},
		{"if without tags", "<!-- bahamas:if -->\n<!-- bahamas:end -->", []string{"src/a.md:1: if: tags is missing"}},
		{"tags without value", "<!-- bahamas:if tags -->\n<!-- bahamas:end -->", []string{"src/a.md:1: if: tags needs a value", "src/a.md:1: if: tags is missing"}},
		{"unknown tag", "<!-- bahamas:if tags=nope -->\n<!-- bahamas:end -->", []string{"src/a.md:1: the tag nope is not in the tags"}},
		{"empty entry", "<!-- bahamas:if tags=\"deploys,\" -->\n<!-- bahamas:end -->", []string{"src/a.md:1: tags has an empty entry"}},
		{"unknown attribute", "<!-- bahamas:if tags=deploys id=a -->\n<!-- bahamas:end -->", []string{"src/a.md:1: there is no attribute \"id\""}},
		{"attribute twice", "<!-- bahamas:if tags=deploys tags=deploys -->\n<!-- bahamas:end -->", []string{"src/a.md:1: tags is given twice"}},
		{"needs a group", "<!-- bahamas:optional-if-unbound needs=tracker -->\n<!-- bahamas:end -->", []string{"src/a.md:1: needs: tracker is not a capability"}},

		// Sections
		{"empty heading", "##\n<!-- bahamas:section id=a -->\n## \n<!-- bahamas:section id=b -->", []string{"src/a.md:1: the heading of a section cannot be empty", "src/a.md:3: the heading of a section cannot be empty"}},
		{"section without id", "## A\n<!-- bahamas:section -->", []string{"src/a.md:2: section: id is missing"}},
		{"bad id", "## A\n<!-- bahamas:section id=A -->", []string{"src/a.md:2: the id \"A\" is not a lower-case word"}},
		{"id twice", section + section, []string{"src/a.md:4: the id one is already used at src/a.md:2"}},
		{"level 3", "### A\n<!-- bahamas:section id=a -->", []string{"src/a.md:2: has to follow a level 2 heading"}},
		{"not on the next line", "## A\n\n<!-- bahamas:section id=a -->", []string{"src/a.md:3: has to follow a level 2 heading"}},
		{"first line", "<!-- bahamas:section id=a -->", []string{"src/a.md:1: has to follow a level 2 heading"}},
		{"after another directive", "## A\n<!-- bahamas:if tags=deploys -->\n<!-- bahamas:section id=a -->\n<!-- bahamas:end -->", []string{"src/a.md:3: has to follow a level 2 heading"}},
		{"flag with value", "## A\n<!-- bahamas:section id=a optional-if-unbound=yes -->", []string{"src/a.md:2: optional-if-unbound takes no value"}},
		{"needs without the flag", "## A\n<!-- bahamas:section id=a needs=ci.runs -->", []string{"src/a.md:2: needs has no effect without"}},
		{"block around sections", "<!-- bahamas:if tags=deploys -->\n" + section + "x\n## Two\n<!-- bahamas:end -->\ny", nil},
		{"block across a section's end", section + "<!-- bahamas:if tags=deploys -->\n## Two\n<!-- bahamas:end -->",
			[]string{"src/a.md:4: this heading ends section one, but the block opened at src/a.md:3 is still open"}},

		// Layout
		{"number sign without a blank", "##tag\n<!-- bahamas:section id=a -->", []string{"src/a.md:2: has to follow a level 2 heading"}},
		{"heading in a code block", "```\n## A\n```\n", nil},
		{"indented heading", " ## A\n   # B", []string{"src/a.md:1: a heading has to start at the beginning", "src/a.md:2: a heading has to start at the beginning"}},
		{"deeply indented number sign", "    # comment", nil},
		{"tab", "\t- a", []string{"src/a.md:1: indented with a tab"}},
		{"tab before a code block", "- a\n\n\t```\n\tx\n\t```", []string{"src/a.md:3: indented with a tab"}},
		{"tab in a code block", "```\n\ta\n```", nil},
		{"tab on a blank line", "a\n\t\nb", nil},
		{"fence not closed", "a\n```\nb", []string{"src/a.md:2: the code block that starts here is not closed"}},
		{"closed by a shorter fence", "````\n```\n", []string{"src/a.md:1: not closed"}},
		{"closed by the other mark", "```\n~~~\n", []string{"src/a.md:1: not closed"}},
		{"closed by a fence with text", "```\n``` sh\n", []string{"src/a.md:1: not closed"}},
		{"closed by a fence with a no-break space", "```\n```\u00a0\n", []string{"src/a.md:1: not closed"}},
		{"closed by a fence with a space and a tab", "```\n``` \t\n", nil},
		{"closed by a longer fence", "~~~ sh\n~~~~~  \n<!-- bahamas:end -->", []string{"src/a.md:3: no open block"}},
		{"three backticks as a code span", "```a``` is text\n<!-- bahamas:end -->", []string{"src/a.md:2: no open block"}},
		{"fence in a list item's first line", "- ```sh\n  x\n  ```", []string{"src/a.md:1: own line", "src/a.md:3: not closed"}},
		{"not UTF-8", "a\xff", []string{"src/a.md: the file is not UTF-8"}},
		{"byte order mark", "\ufeff## A\n<!-- bahamas:section id=a -->", nil},
		{"old Mac line ends", "## A\r<!-- bahamas:section id=a -->\r", nil},
		{"Windows line ends", "## A\r\n<!-- bahamas:section id=a -->\r\n```\r\nx\r\n```\r\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := load(validManifest, map[string]string{"a.md": tt.text})
			expect(t, err, tt.want...)
		})
	}
}

func TestSeveralFiles(t *testing.T) {
	manifest := strings.Replace(validManifest, `["a.md"]`, `["b/b.md", "a.md"]`, 1)
	_, err := load(manifest, map[string]string{
		"a.md":   "{{nope}}",
		"b/b.md": "x\n{{nope}}\n```\n",
	})
	expect(t, err, "src/b/b.md:2: unknown name", "src/b/b.md:3: not closed", "src/a.md:1: unknown name")
}

func TestProfileTags(t *testing.T) {
	without, err := load(validManifest, map[string]string{"a.md": "x"})
	if err != nil {
		t.Fatal(err)
	}
	with, err := load(validManifest+profiles, map[string]string{"a.md": "x"})
	if err != nil {
		t.Fatal(err)
	}
	const list = "\n  library: Nothing is deployed.\n  service: Something runs."
	for _, tt := range []struct {
		name    string
		p       *Process
		profile string
		more    []string
		want    string // the tags, or a part of the error
	}{
		{"no profiles", without, "", []string{"has-plans"}, "has-plans"},
		{"no profiles, one chosen", without, "service", nil, `the process example has no profiles, but the profile "service" is chosen`},
		{"its tags", with, "service", nil, "deploys"},
		{"and more", with, "service", []string{"has-plans", "deploys"}, "deploys has-plans"},
		{"a profile without tags", with, "library", nil, ""},
		{"a profile without tags, and more", with, "library", []string{"has-plans"}, "has-plans"},
		{"none chosen", with, "", []string{"deploys"}, "the process example has profiles, and none is chosen. Name one with profile in the manifest, or with --profile without a manifest:" + list},
		{"unknown", with, "nope", nil, `has profiles, but not "nope". Name one with profile in the manifest, or with --profile without a manifest:` + list},
	} {
		tags, err := tt.p.ProfileTags(tt.profile, tt.more)
		if got := strings.Join(tags, " "); err == nil && got != tt.want || err != nil && !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got %q, %v", tt.name, got, err)
		}
	}
	if tags := with.Profiles["service"].Tags; len(tags) != 1 {
		t.Errorf("the profile itself changed: %v", tags)
	}
}

// Whatever the text is, Load returns, and says the same thing twice.
func FuzzLoad(f *testing.F) {
	f.Add("## A\n<!-- bahamas:section id=a -->\n1. {{tracker.claim ticket=\"x\" else \"y\"}}\n```\n\\{{\n```\n")
	f.Add("<!-- bahamas:if tags=deploys -->\n<!-- bahamas:end -->\n{{")
	f.Add("<!-- bahamas:end\n~~~\n\"{{a=\"\\")
	f.Fuzz(func(t *testing.T, text string) {
		_, first := load(validManifest, map[string]string{"a.md": text})
		_, second := load(validManifest, map[string]string{"a.md": text})
		if (first == nil) != (second == nil) || first != nil && first.Error() != second.Error() {
			t.Errorf("two runs differ:\n%v\n%v", first, second)
		}
	})
}
