package adapter

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/vocab"
)

const valid = `format = 0
name = "tool"
version = "1.0.0"
params = { repo = { required = true }, host = { default = "example.org" } }

[group.tracker]
name = "Tool at {{param.host}}"
notes = { fallback = "Ask {{codehost.name else \"someone\"}}." }

[group.codehost]
name = "Tool"

[capability."tracker.set_state"]
call = "set {{arg.state}} in {{param.repo}} with {{tracker.name}}, \\{{literally}}"
drops = ["ticket"]

[capability."tracker.set_state".notes]
merge_guard = "Look first: {{codehost.merge_state pr=1}}."
x_ours = "Private."

[[capability."tracker.set_state".variant]]
when = { state = "done" }
call = "close"

[[capability."tracker.set_state".variant]]
when = { state = "review" }
call = "show"

[capability."codehost.merge_state"]
call = "look at {{arg.pr}}"
`

func load(text string) (*Adapter, error) {
	return Load(fstest.MapFS{FileName: {Data: []byte(text)}}, "dir", vocab.Builtin())
}

func TestValid(t *testing.T) {
	a, err := load(valid)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(a.PrivateNotes(), " "); got != "tracker.set_state.note.x_ours" {
		t.Errorf("private notes are %q", got)
	}
	if got := strings.Join(a.Provides("tracker"), " "); got != "set_state" {
		t.Errorf("tracker has %q", got)
	}
	if n := len(a.Capabilities["tracker.set_state"].Variants); n != 2 {
		t.Errorf("%d variants, want 2", n)
	}
}

func TestDefects(t *testing.T) {
	const (
		setState = `capability."tracker.set_state"`
		variant  = setState + ".variant"
	)
	tests := []struct {
		name, old, new string
		want           []string
	}{
		// Unknown keys
		{"unknown key", `name = "tool"`, "name = \"tool\"\nnope = 1", []string{"3: unknown key nope"}},
		{"unknown key of a capability", "drops =", "drop =", []string{`15: unknown key ` + setState + ".drop"}},
		{"unknown key of a variant", `when = { state = "review" }`, `if = { state = "review" }`, []string{"26: unknown key " + variant + ".if"}},
		{"key in another case", "drops =", "Drops =", []string{`15: unknown key ` + setState + ".Drops: write drops, in lower case"}},
		{"plain table for a variant", valid[strings.Index(valid, "[["):], "[" + variant + "]\nwhen = { state = \"done\" }\ncall = \"close\"\n",
			[]string{"21: " + variant + " is a list of tables: write [[" + variant + "]], also if there is only one"}},
		{"other format", "format = 0", "format = 3", []string{"1: format must be 0"}},

		// Names outside the vocabulary
		{"unknown group", "[group.codehost]", "[group.chat]", []string{"10: group.chat is not in the vocabulary", `29: capability."codehost.merge_state" needs a table group.codehost`}},
		{"unknown capability", `[capability."codehost.merge_state"]`, `[capability."codehost.merge"]`,
			[]string{"10: group.codehost has no use", `29: capability."codehost.merge" is not in the vocabulary`}},
		{"unknown note", "merge_guard =", "merge_gaurd =", []string{`18: ` + setState + `.notes.merge_gaurd is not in the vocabulary; there are merge_guard, and private ones start with x_`}},
		{"unknown group note", "fallback =", "fall_back =", []string{"8: group.tracker.notes.fall_back is not in the vocabulary"}},
		{"unknown argument in when", `state = "review"`, `status = "review"`,
			[]string{"25: " + variant + " when: there is no argument status; there are state, ticket", "25: " + variant + " matches some of the same calls"}},
		{"value not permitted in when", `state = "review"`, `state = "reviewed"`, []string{"25: " + variant + ` when: state cannot be "reviewed"`}},
		{"empty value in when", `state = "review"`, `state = ""`, []string{"25: " + variant + " when: state is empty"}},
		{"unknown argument in drops", `["ticket"]`, `["ticket", "branch"]`, []string{"15: " + setState + ".drops names branch, which is not an argument"}},

		// Arguments
		{"argument neither used nor dropped", `drops = ["ticket"]`, "", []string{"13: " + setState + " does not use the argument ticket"}},
		{"argument used and dropped", `["ticket"]`, `["ticket", "state"]`, []string{"15: " + setState + ".drops names state, but the adapter uses it"}},
		{"argument dropped twice", `["ticket"]`, `["ticket", "ticket"]`, []string{"15: " + setState + ".drops names ticket twice"}},

		// Texts
		{"unknown argument in a call", "{{arg.pr}}", "{{arg.pull}} {{arg.pr}}", []string{`30: capability."codehost.merge_state".call {{arg.pull}}: there is no such argument`}},
		{"unknown argument in the second variant", `"show"`, `"{{arg.x}}"`, []string{"25: " + variant + ".call {{arg.x}}: there is no such argument"}},
		{"argument in a note", "Private.", "{{arg.state}}", []string{"{{arg.state}}: only a call can use an argument"}},
		{"argument in a name", `"Tool"`, `"{{arg.pr}}"`, []string{"11: group.codehost.name {{arg.pr}}: a name can only use parameters"}},
		{"group name in a name", `"Tool"`, `"{{tracker.name}}"`, []string{"11: group.codehost.name {{tracker.name}}: a name can only use parameters"}},
		{"capability in a call", "look at", "{{ci.runs}}", []string{"{{ci.runs}}: a call cannot use another capability"}},
		{"note in a call", "look at", "{{tracker.note.fallback}}", []string{"an adapter cannot use a note"}},
		{"note in a note", "Private.", "{{tracker.note.fallback}}", []string{"an adapter cannot use a note"}},
		{"unknown capability in a note", "{{codehost.merge_state pr=1}}", "{{codehost.merge}}", []string{"codehost has no capability merge"}},
		{"wrong argument in a note's call", "pr=1", "ticket=1", []string{"there is no argument ticket"}},
		{"role", "Private.", "{{roles.owner}}", []string{"only a process source can use this"}},
		{"section", "Private.", "{{ref.a}}", []string{"only a process source can use this"}},
		{"else for a parameter", "in {{param.repo}}", `in {{param.repo else \"x\"}}`, []string{"else has no effect here"}},
		{"else for an argument", "{{arg.pr}}", `{{arg.pr else \"x\"}}`, []string{"else has no effect here"}},
		{"syntax", "look at", "{{", []string{"30: capability.\"codehost.merge_state\".call placeholder"}},
		{"carriage return in a call", "look at", `look\rat`, []string{"call contains a line break"}},
		{"blank call", `"show"`, `"  "`, []string{"25: " + variant + ".call starts or ends with white space"}},
		{"blank note", "Private.", " ", []string{".x_ours starts or ends with white space"}},
		{"blank at the end of a name", `"Tool"`, `"Tool "`, []string{"11: group.codehost.name starts or ends with white space"}},
		{"blank default", `"example.org"`, `" "`, []string{"4: params.host is blank"}},
		{"required argument missing in a note's call", "Private.", "{{tracker.file}} {{tracker.set_state}}", []string{"{{tracker.set_state}}: the argument state is missing"}},
		{"line break in a call", "look at", `look\nat`, []string{"30: capability.\"codehost.merge_state\".call contains a line break"}},
		{"line break in a note", "Private.", `Pri\nvate.`, []string{".x_ours contains a line break"}},
		{"line break in a name", `"Tool"`, `"To\nol"`, []string{"11: group.codehost.name contains a line break"}},

		// What has to be there
		{"no group table", "[group.codehost]\nname = \"Tool\"\n", "", []string{"needs a table group.codehost with the name of the tool"}},
		{"no group name", `name = "Tool"`, "", []string{"10: group.codehost.name is missing"}},
		{"no call", `call = "look at {{arg.pr}}"`, `drops = ["pr"]`, []string{"29: capability.\"codehost.merge_state\".call is missing"}},
		{"variant without call", `call = "show"`, "", []string{"25: " + variant + " needs a call"}},
		{"variant without when", `when = { state = "review" }`, "", []string{"25: " + variant + " needs a when", "25: " + variant + " matches some of the same calls"}},
		{"empty note", "Private.", "", []string{".x_ours is empty"}},

		// Variants
		{"overlapping variants", `when = { state = "review" }`, `when = { ticket = "a" }`,
			[]string{"15: " + setState + ".drops names ticket, but", "25: " + variant + " matches some of the same calls as the variant at dir/adapter.toml:21"}},

		// Parameters
		{"undeclared parameter", "{{param.host}}", "{{param.hots}} {{param.host}}", []string{"7: group.tracker.name {{param.hots}}: the parameter is not declared"}},
		{"unused parameter", " at {{param.host}}", "", []string{"4: params.host is not used"}},
		{"neither required nor default", "{ required = true }", "{ required = false }", []string{"4: params.repo needs either"}},
		{"required and default", "{ required = true }", `{ required = true, default = "x" }`, []string{"4: params.repo cannot be required and have a default"}},
		{"empty default", `"example.org"`, `""`, []string{"4: params.host has an empty default"}},
		{"default with a placeholder", `"example.org"`, `"{{x}}"`, []string{"4: params.host contains {{"}},
		{"parameter name", "host = {", "Host = {", []string{"4: params.Host must have a lower-case word", "4: params.Host is not used", "7: group.tracker.name {{param.host}}: the parameter is not declared"}},

		{"unknown detect", "{ required = true }", `{ required = true, detect = "remote" }`, []string{`4: params.repo.detect cannot be "remote"; it can be remote-path or default-branch`}},

		{"name", `name = "tool"`, `name = "Tool"`, []string{"2: name must be"}},
		{"reserved name", `name = "tool"`, `name = "unavailable"`, []string{"2: name must be"}},
		{"version", "1.0.0", "1", []string{"3: version must be"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Count(valid, tt.old) != 1 {
				t.Fatalf("%q is in the valid adapter %d times", tt.old, strings.Count(valid, tt.old))
			}
			_, err := load(strings.Replace(valid, tt.old, tt.new, 1))
			var defects diag.Problems
			if !errors.As(err, &defects) || len(defects) != len(tt.want) {
				t.Fatalf("want %d defects, got:\n%v", len(tt.want), err)
			}
			for i, d := range defects {
				if !strings.Contains(strings.TrimPrefix(d.Error(), "dir/adapter.toml:"), tt.want[i]) || d.Pos.Line == 0 {
					t.Errorf("defect %d is\n  %s\nwant\n  %s", i+1, d.Error(), tt.want[i])
				}
			}
		})
	}
}

// The example in the reference has to be valid.
func TestReference(t *testing.T) {
	page, err := os.ReadFile("../../docs/reference/adapters.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(page), "```toml\n")
	example, _, _ := strings.Cut(rest, "```")
	if _, err := load(example); err != nil {
		t.Error(err)
	}
}

func TestDetect(t *testing.T) {
	for _, where := range []string{RemotePath, DefaultBranch} {
		a, err := load(strings.Replace(valid, "{ required = true }", `{ required = true, detect = "`+where+`" }`, 1))
		if err != nil || a.Params["repo"].Detect != where || a.Params["host"].Detect != "" {
			t.Errorf("%s: %+v, %v", where, a, err)
		}
	}
}

func TestNoCapability(t *testing.T) {
	_, err := load("format = 0\nname = \"a\"\nversion = \"1.0.0\"\n")
	if err == nil || !strings.Contains(err.Error(), "provides at least one capability") {
		t.Errorf("error is %v", err)
	}
}

func TestOverlap(t *testing.T) {
	type when = map[string]string
	tests := []struct {
		a, b when
		want bool
	}{
		{when{"x": "1"}, when{"x": "2"}, false},
		{when{"x": "1"}, when{"x": "1"}, true},
		{when{"x": "1"}, when{"y": "1"}, true},
		{when{"x": "1", "y": "1"}, when{"x": "1", "y": "2"}, false},
		{when{"x": "1", "y": "1"}, when{"y": "1"}, true},
	}
	for _, tt := range tests {
		if overlap(tt.a, tt.b) != tt.want || overlap(tt.b, tt.a) != tt.want {
			t.Errorf("overlap(%v, %v) is not %v", tt.a, tt.b, tt.want)
		}
	}
}

func TestOpen(t *testing.T) {
	if got := Builtins(); !slices.Equal(got, []string{"bare", "git", "github"}) {
		t.Errorf("the built-in adapters are %v", got)
	}
	for _, name := range Builtins() {
		a, err := Open("", BuiltinPrefix+name, vocab.Builtin())
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if a.Name != name {
			t.Errorf("the adapter %s calls itself %s", name, a.Name)
		}
	}
	if a, err := Open("../../examples", "adapters/files", vocab.Builtin()); err != nil || a.Name != "files" {
		t.Errorf("the example adapter: %v", err)
	}
	for ref, want := range map[string]string{
		"builtin:nope": "there is no built-in adapter",
		"builtin:":     "there is no built-in adapter",
		"builtin:..":   "there is no built-in adapter",
		"nope":         "nope/adapter.toml does not exist",
	} {
		var defects diag.Problems
		if _, err := Open("", ref, vocab.Builtin()); err == nil || !strings.Contains(err.Error(), want) || errors.As(err, &defects) {
			t.Errorf("%s: error is %v, want %q", ref, err, want)
		}
	}
}
