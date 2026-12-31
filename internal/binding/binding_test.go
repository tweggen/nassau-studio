package binding

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go.nassau-records.de/bahamas/internal/compile"
	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/vocab"
)

const toolAdapter = `format = 0
name = "tool"
version = "1.0.0"
params = { repo = { required = true }, host = { default = "example.org" } }

[group.tracker]
name = "Tool at {{param.host}}"
[group.tracker.notes]
fallback = "Ask {{codehost.name}}."
x_read = "See {{tracker.read}}."
x_empty = "{{codehost.name else \"\"}}"
shaping = "Ask {{codehost.name else \"someone\"}}, or {{codehost.merge_state pr=1 else \"look\"}}."

[capability."tracker.claim"]
call = "claim {{arg.ticket}} on {{arg.branch}} in {{param.repo}}"
notes = { holder = "See {{codehost.merge_state}}." }

[capability."tracker.read"]
call = "read {{arg.ticket}} at {{codehost.name}}"

[capability."tracker.release"]
call = "release {{arg.ticket}} at {{codehost.name else \"home\"}} \\{{x}}"

[capability."tracker.set_state"]
call = "set {{arg.state}}"
[[capability."tracker.set_state".variant]]
when = { state = "done" }
call = "close"
[[capability."tracker.set_state".variant]]
when = { state = "review", ticket = "T" }
call = "show T"
`

const hostAdapter = `format = 0
name = "host"
version = "1.0.0"
[group.codehost]
name = "Host"
[capability."codehost.merge_state"]
call = "look at {{arg.pr}}"
[group.tracker]
name = "Host tickets"
[capability."tracker.next"]
call = "take one"
`

const validBinding = `format = 0
name = "house"

[adapters]
mine = "adapters/tool"
host = "adapters/host"

[bind]
tracker = "mine"
"tracker.next" = "host"
codehost = "host"
knowledge = "unavailable"

[params.mine]
repo = "a/b"

[targets.claude-md.roles]
reviewer = "a subagent"
`

func load(t *testing.T, text string, overrides map[string]string) (*Binding, error) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"b.toml":                     text,
		"adapters/tool/adapter.toml": toolAdapter,
		"adapters/host/adapter.toml": hostAdapter,
		"adapters/bad/adapter.toml":  strings.Replace(hostAdapter, "Host", "{{", 1),
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := Load(filepath.Join(dir, "b.toml"), overrides, vocab.Builtin())
	var problems diag.Problems
	if errors.As(err, &problems) {
		for i := range problems {
			problems[i].Pos.File = strings.TrimPrefix(problems[i].Pos.File, filepath.ToSlash(dir)+"/")
		}
		err = problems
	}
	return b, err
}

func edit(t *testing.T, old, new string) string {
	t.Helper()
	if strings.Count(validBinding, old) != 1 {
		t.Fatalf("%q is in the valid binding %d times", old, strings.Count(validBinding, old))
	}
	return strings.Replace(validBinding, old, new, 1)
}

func TestLoadRejects(t *testing.T) {
	tests := []struct {
		name, old, new, want string
	}{
		{"unknown key", "[bind]", "[bnid]", "b.toml:8: unknown key bnid"},
		{"format", "format = 0", "format = 9", "b.toml:1: format must be 0"},
		{"name", `"house"`, `"House"`, "b.toml:2: name must be"},
		{"reserved adapter name", "[bind]", "unavailable = \"adapters/host\"\n[bind]", `b.toml:8: adapters.unavailable must have a lower-case word`},
		{"absolute path", `"adapters/host"`, `"/adapters/host"`, "b.toml:6: adapters.host must be builtin:NAME or a directory"},
		{"backslash", `"adapters/host"`, `'adapters\host'`, "b.toml:6: adapters.host must be builtin:NAME or a directory"},
		{"no such adapter", `"adapters/host"`, `"adapters/nope"`, "b.toml:6: adapters.host cannot be read"},
		{"no such built-in", `"adapters/host"`, `"builtin:nope"`, "b.toml:6: adapters.host cannot be read: there is no built-in adapter"},
		{"defective adapter", `"adapters/host"`, `"adapters/bad"`, "adapters/bad/adapter.toml:5: group.codehost.name placeholder"},
		{"unknown row", "knowledge =", "knowlegde =", "b.toml:12: bind.knowlegde is neither a group nor a capability"},
		{"unknown adapter in a row", `codehost = "host"`, `codehost = "hots"`, `b.toml:11: bind.codehost names "hots"`},
		{"adapter without the group", `knowledge = "unavailable"`, `knowledge = "host"`, "b.toml:12: bind.knowledge names host, which provides nothing of this group"},
		{"adapter without the capability", `"tracker.next" = "host"`, `"tracker.claim" = "host"`, `b.toml:10: bind."tracker.claim" names host, which does not provide this capability`},
		{"missing parameter", `repo = "a/b"`, "", "b.toml:14: params.mine.repo is missing"},
		{"missing parameter without a table", "[params.mine]\nrepo = \"a/b\"\n", "", "b.toml:5: params.mine.repo is missing"},
		{"blank parameter", `"a/b"`, `" "`, "b.toml:15: params.mine.repo is blank"},
		{"unknown parameter", `repo = "a/b"`, "repo = \"a/b\"\nrep = \"x\"", "b.toml:16: params.mine.rep is not a parameter"},
		{"empty parameter", `"a/b"`, `""`, "b.toml:15: params.mine.repo is empty"},
		{"parameter with a line break", `"a/b"`, `"a\nb"`, "b.toml:15: params.mine.repo contains a line break"},
		{"parameter with a control character", `"a/b"`, `"a\u007Fb"`, "b.toml:15: params.mine.repo contains a control character"},
		{"parameters of no adapter", "[targets", "[params.other]\nx = \"y\"\n[targets", "b.toml:17: params.other is for an adapter that this binding does not have"},
		{"unknown target", "[targets.claude-md.roles]", "[targets.claude.roles]", "b.toml:17: targets.claude is not a target"},
		{"unknown role", "reviewer =", "judge =", "b.toml:18: targets.claude-md.roles.judge is not a role"},
		{"role with a line break", `"a subagent"`, `"a\nb"`, "b.toml:18: targets.claude-md.roles.reviewer contains a line break"},
		{"role with a placeholder", `"a subagent"`, `"{{param.repo}}"`, "b.toml:18: targets.claude-md.roles.reviewer contains {{"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := load(t, edit(t, tt.old, tt.new), nil)
			var problems diag.Problems
			if !errors.As(err, &problems) || len(problems) != 1 || !strings.HasPrefix(problems[0].Error(), tt.want) {
				t.Errorf("got\n%v\nwant one problem\n%s", err, tt.want)
			}
		})
	}
	if _, err := Load("nope.toml", nil, vocab.Builtin()); err == nil || err.Error() != "nope.toml does not exist" {
		t.Errorf("error for a missing file is %v", err)
	}
}

func TestOverrides(t *testing.T) {
	b, err := load(t, edit(t, `repo = "a/b"`, `host = "h"`), map[string]string{"mine.repo": "c/d", "mine.host": "i"})
	if err != nil {
		t.Fatal(err)
	}
	r := b.For("claude-md")
	if got, _ := r.Call("tracker.claim", nil); got != "claim <ticket> on <branch> in c/d" {
		t.Errorf("the call is %q", got)
	}
	if got, _, _ := r.Name("tracker"); got != "Tool at i" {
		t.Errorf("the name is %q", got)
	}
	b, err = load(t, edit(t, "[params.mine]\nrepo = \"a/b\"\n", ""), map[string]string{"mine.repo": "c/d"})
	if err != nil {
		t.Fatalf("without a table params: %v", err)
	}
	if got, _ := b.For("claude-md").Call("tracker.claim", nil); got != "claim <ticket> on <branch> in c/d" {
		t.Errorf("without a table params the call is %q", got)
	}
	for param, want := range map[string]string{
		"other.repo": "parameter other.repo: write it as ADAPTER.NAME; the adapters of this binding are host, mine",
		"mine":       "parameter mine: write it as",
		"mine.nope":  "params.mine.nope is not a parameter",
	} {
		if _, err := load(t, validBinding, map[string]string{param: "x"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error is %v", param, err)
		}
	}
	if _, err := load(t, validBinding, map[string]string{"mine.repo": "a\nb"}); err == nil || !strings.Contains(err.Error(), "parameter mine.repo contains a line break") {
		t.Errorf("error is %v", err)
	}
}

func TestResolve(t *testing.T) {
	b, err := load(t, validBinding, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := b.For("claude-md")

	calls := []struct {
		capability string
		args       map[string]string
		want       string
	}{
		{"tracker.claim", map[string]string{"ticket": "7"}, "claim 7 on <branch> in a/b"},
		{"tracker.next", nil, "take one"}, // the row for the capability wins
		{"tracker.read", nil, "read <ticket> at Host"},
		{"tracker.set_state", map[string]string{"state": "blocked"}, "set blocked"},
		{"tracker.set_state", map[string]string{"state": "done"}, "close"},
		{"tracker.set_state", map[string]string{"state": "review"}, "set review"},
		{"tracker.set_state", map[string]string{"state": "review", "ticket": "T"}, "show T"},
		{"workspace.remove_worktree", nil, "`git worktree remove ../<repo>-<ticket>`"},
	}
	for _, tt := range calls {
		if ok, err := r.Available(tt.capability); !ok || err != nil {
			t.Errorf("%s is not available: %v", tt.capability, err)
		}
		if got, err := r.Call(tt.capability, tt.args); got != tt.want || err != nil {
			t.Errorf("%s %v is %q (%v), want %q", tt.capability, tt.args, got, err, tt.want)
		}
	}
	if ok, err := r.Available("knowledge.ask"); ok || err != nil {
		t.Errorf("knowledge.ask: %v, %v", ok, err)
	}
	for capability, want := range map[string]string{
		"ci.runs":                "no row of the binding house covers ci.runs",
		"tracker.link":           "the binding house has mine for tracker, but that adapter does not provide tracker.link",
		"codehost.delete_branch": "but that adapter does not provide codehost.delete_branch",
	} {
		if ok, err := r.Available(capability); ok || err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, %v", capability, ok, err)
		}
	}

	if name, ok, err := r.Name("tracker"); name != "Tool at example.org" || !ok || err != nil {
		t.Errorf("tracker is %q, %v, %v", name, ok, err)
	}
	if _, ok, err := r.Name("knowledge"); ok || err != nil {
		t.Errorf("knowledge: %v, %v", ok, err)
	}
	if _, _, err := r.Name("ci"); err == nil || errors.Is(err, compile.ErrNoSpeaker) {
		t.Errorf("ci: %v", err)
	}

	if text, ok := r.Role("reviewer"); text != "a subagent" || !ok {
		t.Errorf("reviewer is %q", text)
	}
	if _, ok := b.For("agents-md").Role("reviewer"); ok {
		t.Error("a role of one target is used for another")
	}
}

// Notes under bindings that differ in the group a note relies on.
func TestNotes(t *testing.T) {
	const speaks, unavailable, onlyRows, unbound = `codehost = "host"`, `codehost = "unavailable"`, `"codehost.merge_state" = "host"`, ``
	tests := []struct {
		codehost, about, key string
		want                 string // "-" if nobody supplies the note
		err                  string
	}{
		{speaks, "tracker", "fallback", "Ask Host.", ""},
		{speaks, "tracker", "shaping", "Ask Host, or look at 1.", ""},
		{speaks, "tracker.claim", "holder", "See look at <pr>.", ""},
		{speaks, "tracker", "x_read", "See read <ticket> at Host.", ""},
		{unavailable, "tracker", "x_read", "", "the call of the adapter mine for tracker.read uses {{codehost.name}}: unavailable in this binding; that adapter needs an else"},
		{unavailable, "tracker", "x_empty", "-", ""},
		{speaks, "tracker.claim", "unshaped", "-", ""},
		{speaks, "tracker.next", "x_any", "-", ""},
		{speaks, "knowledge", "fallback", "-", ""},
		{speaks, "knowledge.brief", "delivery", "-", ""},

		{unavailable, "tracker", "fallback", "-", ""},
		{unavailable, "tracker", "shaping", "Ask someone, or look.", ""},
		{unavailable, "tracker.claim", "holder", "-", ""},

		{onlyRows, "tracker", "fallback", "-", ""},
		{onlyRows, "tracker", "shaping", "Ask someone, or look at 1.", ""},
		{onlyRows, "codehost", "fallback", "-", ""},
		{onlyRows, "codehost.merge_state", "before_push", "-", ""},

		{unbound, "tracker", "fallback", "", "the note of the adapter mine uses {{codehost.name}}: no row of the binding house covers the group codehost"},
		{unbound, "tracker", "shaping", "", "no row of the binding house covers the group codehost"},
		{unbound, "tracker.claim", "holder", "", "no row of the binding house covers codehost.merge_state"},
		{unbound, "codehost.merge_state", "before_push", "", "no row of the binding house covers codehost.merge_state"},
		{unbound, "codehost", "fallback", "", "no row of the binding house covers the group codehost"},
	}
	for _, tt := range tests {
		b, err := load(t, edit(t, speaks, tt.codehost), nil)
		if err != nil {
			t.Fatal(err)
		}
		text, ok, err := b.For("claude-md").Note(tt.about, tt.key)
		switch {
		case tt.err != "":
			if err == nil || !strings.Contains(err.Error(), tt.err) {
				t.Errorf("with %q, %s of %s: error is %v, want %q", tt.codehost, tt.key, tt.about, err, tt.err)
			}
		case err != nil || ok != (tt.want != "-") || ok && text != tt.want:
			t.Errorf("with %q, %s of %s is %q, %v, %v; want %q", tt.codehost, tt.key, tt.about, text, ok, err, tt.want)
		}
	}
}

// A call that uses the name of a group nobody speaks for.
func TestCallWithoutSpeaker(t *testing.T) {
	for _, row := range []string{`codehost = "unavailable"`, `"codehost.merge_state" = "host"`} {
		b, err := load(t, edit(t, `codehost = "host"`, row), nil)
		if err != nil {
			t.Fatal(err)
		}
		r := b.For("claude-md")
		if got, err := r.Call("tracker.release", nil); got != "release <ticket> at home {{x}}" || err != nil {
			t.Errorf("with else: %q, %v", got, err)
		}
		want := "the call of the adapter mine for tracker.read uses {{codehost.name}}: unavailable in this binding; that adapter needs an else text there, or the group a row"
		if _, err := r.Call("tracker.read", nil); err == nil || err.Error() != want {
			t.Errorf("without else: %v, want %s", err, want)
		}
	}
}

// An unbound group is an error even where the call has an else text for it.
func TestCallWithUnboundGroup(t *testing.T) {
	b, err := load(t, edit(t, `codehost = "host"`, ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, capability := range []string{"tracker.read", "tracker.release"} {
		want := "the call of the adapter mine for " + capability + " uses {{codehost.name}}: no row of the binding house covers the group codehost"
		if _, err := b.For("claude-md").Call(capability, nil); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v, want %s", capability, err, want)
		}
	}
}

func TestUsed(t *testing.T) {
	const more = "[adapters]\nunused = \"adapters/tool\"\ngit = \"adapters/./tool\"\nbare = \"builtin:bare\"\n"
	doc := strings.NewReplacer("[adapters]\n", more, `knowledge = "unavailable"`, `knowledge = "bare"`,
		"[params.mine]", "[params.unused]\nrepo = \"a/b\"\n[params.git]\nrepo = \"a/b\"\n[params.mine]", `"adapters/tool"`+"\nhost", `"adapters/../adapters/tool"`+"\nhost").Replace(validBinding)
	b, err := load(t, doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Without a row, the built-in adapter git provides the workspace. That is not the one named git here.
	if want := map[string]string{"adapters/../adapters/tool": "tool", "adapters/host": "host"}; !maps.Equal(b.Used, want) {
		t.Errorf("got %v, want %v", b.Used, want)
	}
}

func TestWorkspaceRowWins(t *testing.T) {
	b, err := load(t, edit(t, `knowledge = "unavailable"`, `workspace = "unavailable"`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := b.For("claude-md").Available("workspace.create_worktree"); ok || err != nil {
		t.Errorf("available: %v, %v", ok, err)
	}
}

// The built-in adapters fit a process with its own name for checkouts, and github can serve several
// groups in one sentence without repeating itself.
func TestBuiltins(t *testing.T) {
	const doc = `format = 0
name = "own"
[adapters]
git = "builtin:git"
github = "builtin:github"
[bind]
workspace = "git"
tracker = "github"
codehost = "github"
ci = "github"
[params.git]
worktree = "../checkouts/<repo>-"
[params.github]
repo = "a/b"
`
	b, err := load(t, doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := b.For("claude-md")
	args := map[string]string{"ticket": "7", "branch": "7-x"}
	for capability, want := range map[string]string{
		"workspace.create_worktree": "`git fetch origin && git worktree add --no-track -b 7-x ../checkouts/<repo>-7 origin/main`",
		"workspace.remove_worktree": "`git worktree remove ../checkouts/<repo>-7`",
	} {
		if got, err := r.Call(capability, args); got != want || err != nil {
			t.Errorf("%s is %q (%v), want %q", capability, got, err, want)
		}
	}
	seen := map[string]string{}
	for _, group := range []string{"tracker", "codehost", "ci"} {
		note, ok, err := r.Note(group, "fallback")
		if !ok || err != nil {
			t.Errorf("%s has no fallback: %v", group, err)
		}
		if other, ok := seen[note]; ok {
			t.Errorf("%s and %s have the same fallback: %s", group, other, note)
		}
		seen[note] = group
	}
}

func TestParams(t *testing.T) {
	files := func(text string) fstest.MapFS {
		return fstest.MapFS{
			"bindings/b.toml":                     {Data: []byte(text)},
			"bindings/adapters/tool/adapter.toml": {Data: []byte(strings.Replace(toolAdapter, "required = true", `required = true, detect = "remote-path"`, 1))},
			"bindings/adapters/host/adapter.toml": {Data: []byte(hostAdapter)},
		}
	}
	builtin := func(branch string, unnamed bool) map[string]Param {
		return map[string]Param{
			"git.remote": {"", "origin", unnamed}, "git.branch": {"default-branch", branch, unnamed}, "git.worktree": {"", "../<repo>-", unnamed},
		}
	}
	for name, c := range map[string]struct {
		text string
		repo string
		git  map[string]Param
	}{
		"by default":    {validBinding, "a/b", builtin("main", true)},
		"missing value": {edit(t, "repo = \"a/b\"\n", ""), "", builtin("main", true)},
		"no workspace":  {edit(t, `codehost = "host"`, "codehost = \"host\"\nworkspace = \"unavailable\""), "a/b", nil},
		"named": {strings.NewReplacer("[bind]", "git = \"builtin:git\"\n[bind]\nworkspace = \"git\"", "[params.mine]", "[params.git]\nbranch = \"trunk\"\n[params.mine]").Replace(validBinding),
			"a/b", builtin("trunk", false)},
		"named without a row": {strings.NewReplacer("[bind]", "git = \"builtin:git\"\n[bind]", "[params.mine]", "[params.git]\nbranch = \"trunk\"\n[params.mine]").Replace(validBinding),
			"a/b", builtin("main", true)},
	} {
		want := map[string]Param{"mine.repo": {"remote-path", c.repo, false}, "mine.host": {"", "example.org", false}}
		maps.Copy(want, c.git)
		if got, err := Params(files(c.text), "bindings/b.toml", vocab.Builtin()); err != nil || !maps.Equal(got, want) {
			t.Errorf("%s: got %v, %v, want %v", name, got, err, want)
		}
	}
	for text, want := range map[string]string{
		"format = 1\n":           "format must be 0",
		"format = 0\nnope = 1\n": "unknown key nope",
		edit(t, `host = "adapters/host"`, `host = "adapters/gone"`): "bindings/adapters/gone/adapter.toml does not exist",
	} {
		if _, err := Params(files(text), "bindings/b.toml", vocab.Builtin()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error is %v, want %q", err, want)
		}
	}
	if _, err := Params(files(""), "gone.toml", vocab.Builtin()); err == nil || !strings.Contains(err.Error(), "gone.toml does not exist") {
		t.Errorf("without the file: %v", err)
	}
}
