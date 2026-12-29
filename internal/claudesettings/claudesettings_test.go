package claudesettings

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/wiring"
)

func pack(name string, hooks ...wiring.Hook) *wiring.Package {
	p := &wiring.Package{Harness: wiring.ClaudeCode, Name: name, Hooks: hooks}
	for _, h := range hooks {
		p.Files = append(p.Files, h.Run)
	}
	return p
}

// two returns two packages, not in the order of their names.
func two() []*wiring.Package {
	return []*wiring.Package{
		pack("tool",
			wiring.Hook{Event: "SessionStart", Matcher: "startup|resume", Run: "hooks/start.sh", Timeout: 20},
			wiring.Hook{Event: "PreToolUse", Run: "hooks/before.sh", Timeout: 5}),
		pack("a", wiring.Hook{Event: "SessionStart", Matcher: "<&>", Run: "hooks/x.sh", Timeout: 1}),
	}
}

// What the settings have for two.
const (
	entryA      = `{"type": "command", "shell": "bash", "timeout": 1, "command": "bash \"$CLAUDE_PROJECT_DIR\"/.claude/hooks/a/x.sh # bahamas"}`
	entryStart  = `{"type": "command", "shell": "bash", "timeout": 20, "command": "bash \"$CLAUDE_PROJECT_DIR\"/.claude/hooks/tool/start.sh # bahamas"}`
	entryBefore = `{"type": "command", "shell": "bash", "timeout": 5, "command": "bash \"$CLAUDE_PROJECT_DIR\"/.claude/hooks/tool/before.sh # bahamas"}`
	groupA      = `{"matcher": "<&>", "hooks": [` + entryA + `]}`
	groupStart  = `{"matcher": "startup|resume", "hooks": [` + entryStart + `]}`
	groupBefore = `{"hooks": [` + entryBefore + `]}`
	stale       = `{"type": "command", "command": "bash \"$CLAUDE_PROJECT_DIR\"/.claude/hooks/gone/x.sh # bahamas"}`
	own         = `{"type": "command", "command": "echo own"}`
	groupOwn    = `{"matcher": "Bash", "hooks": [` + own + `]}`

	both = `"SessionStart": [` + groupA + `, ` + groupStart + `], "PreToolUse": [` + groupBefore + `]`
)

func hooksOnly(events string) string { return `{"hooks": {` + events + `}}` }

// indented returns the text in the form that is written.
func indented(t *testing.T, text string) string {
	t.Helper()
	v, err := parse(text)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	v.write(&b, "")
	return b.String() + "\n"
}

func TestNewFile(t *testing.T) {
	const want = `{
  "hooks": {
    "SessionStart": [
      {
        "matcher": "<&>",
        "hooks": [
          {
            "type": "command",
            "shell": "bash",
            "timeout": 1,
            "command": "bash \"$CLAUDE_PROJECT_DIR\"/.claude/hooks/a/x.sh # bahamas"
          }
        ]
      },
      {
        "matcher": "startup|resume",
        "hooks": [
          {
            "type": "command",
            "shell": "bash",
            "timeout": 20,
            "command": "bash \"$CLAUDE_PROJECT_DIR\"/.claude/hooks/tool/start.sh # bahamas"
          }
        ]
      }
    ],
    "PreToolUse": [
      {
        "hooks": [
          {
            "type": "command",
            "shell": "bash",
            "timeout": 5,
            "command": "bash \"$CLAUDE_PROJECT_DIR\"/.claude/hooks/tool/before.sh # bahamas"
          }
        ]
      }
    ]
  }
}
`
	r, err := Plan("", false, two())
	if err != nil || !reflect.DeepEqual(r, &Result{Text: want}) {
		t.Errorf("got %+v, %v\nwant\n%s", r, err, want)
	}
	for _, packages := range [][]*wiring.Package{nil, {pack("tool")}} {
		if r, err := Plan("", false, packages); err != nil || !reflect.DeepEqual(r, &Result{Current: true}) {
			t.Errorf("without a hook: %+v, %v", r, err)
		}
	}
}

// Each text stays as it is.
func TestCurrent(t *testing.T) {
	for name, text := range map[string]string{
		"as written":       hooksOnly(both),
		"white space":      "\r\n\t" + strings.ReplaceAll(hooksOnly(both), " [", "[\r\n\t"),
		"other order":      hooksOnly(`"PreToolUse": [` + groupBefore + `], "SessionStart": [` + groupA + `, ` + groupStart + `]`),
		"other spelling":   strings.NewReplacer(`"timeout": 20`, `"timeout": 2.0e1`, "bahamas", `baham\u0061s`, `"shell"`, `"sh\u0065ll"`).Replace(hooksOnly(both)),
		"keys in an entry": strings.Replace(hooksOnly(both), `"type": "command", "shell": "bash", "timeout": 1, `, `"timeout": 1, "shell": "bash", "type": "command", `, 1),
		"others between": hooksOnly(`"SessionStart": [` + groupOwn + `, ` + groupA + `, ` + groupOwn + `, ` + groupStart + `, ` + groupOwn + `], "Stop": [` + groupOwn + `], ` +
			`"PreToolUse": [{"hooks": []}, ` + groupBefore + `], "Notification": []`),
	} {
		r, err := Plan(text, true, two())
		if err != nil || !r.Current || r.Text != text {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
	for _, text := range []string{`{}`, `{"hooks":{}}`, `{"hooks":{"Stop":[]}}`, hooksOnly(`"Stop": [` + groupOwn + `]`)} {
		if r, err := Plan(text, true, nil); err != nil || !r.Current || r.Text != text {
			t.Errorf("without a package, %s: %+v, %v", text, r, err)
		}
	}
}

func TestEdit(t *testing.T) {
	start := func(groups ...string) string {
		return hooksOnly(`"SessionStart": [` + strings.Join(groups, ", ") + `], "PreToolUse": [` + groupBefore + `]`)
	}
	group := func(entries ...string) string {
		return `{"matcher": "x", "hooks": [` + strings.Join(entries, ", ") + `]}`
	}
	tests := []struct{ name, text, want string }{
		{"empty object", `{}`, hooksOnly(both)},
		{"no hooks", `{"a": 1, "b": [ ]}`, `{"a": 1, "b": [], "hooks": {` + both + `}}`},
		{"empty hooks", `{"hooks": {}, "a": 1}`, `{"hooks": {` + both + `}, "a": 1}`},
		{"empty list", hooksOnly(`"PreToolUse": [], "Stop": []`), hooksOnly(`"PreToolUse": [` + groupBefore + `], "Stop": [], "SessionStart": [` + groupA + `, ` + groupStart + `]`)},
		{"after others", start(groupOwn), start(groupOwn, groupA, groupStart)},
		{"one is missing", start(groupA, groupOwn), start(groupOwn, groupA, groupStart)},
		{"wrong order", start(groupStart, groupA), start(groupA, groupStart)},
		{"twice", start(groupA, groupStart, groupStart), start(groupA, groupStart)},
		{"stale", start(group(stale), groupA, groupStart), start(groupA, groupStart)},
		{"changed timeout", start(groupA, strings.Replace(groupStart, "20", "21", 1)), start(groupA, groupStart)},
		{"changed file", start(groupA, strings.Replace(groupStart, "start.sh", "stop.sh", 1)), start(groupA, groupStart)},
		{"changed matcher", start(groupA, strings.Replace(groupStart, "resume", "clear", 1)), start(groupA, groupStart)},
		{"no matcher", start(groupA, `{"hooks": [`+entryStart+`]}`), start(groupA, groupStart)},
		{"matcher too many", strings.Replace(start(groupA, groupStart), groupBefore, group(entryBefore), 1), start(groupA, groupStart)},
		{"more keys in the entry", start(groupA, strings.Replace(groupStart, `"timeout"`, `"async": true, "timeout"`, 1)), start(groupA, groupStart)},
		{"more keys in the group", start(groupA, strings.Replace(groupStart, `"hooks"`, `"x": 1, "hooks"`, 1)), start(groupA, groupStart)},
		{"other type", start(groupA, strings.Replace(groupStart, `"type": "command"`, `"type": 1`, 1)), start(groupA, groupStart)},
		{"both in one group", start(group(entryA, entryStart)), start(groupA, groupStart)},
		{"in an event without any", hooksOnly(both + `, "Stop": [` + group(entryA) + `]`), hooksOnly(both)},
		{"in an event without any, beside others", hooksOnly(both + `, "Stop": [` + groupOwn + `, ` + group(entryA) + `]`), hooksOnly(both + `, "Stop": [` + groupOwn + `]`)},
		{"entry of another in the group", start(groupA, strings.Replace(groupStart, entryStart, entryStart+`, `+own, 1)), start(`{"matcher": "startup|resume", "hooks": [`+own+`]}`, groupA, groupStart)},
		{"group with others keeps all", start(`{"x": [1], "hooks": [` + own + `, ` + stale + `, {"type": "prompt"}], "matcher": "y"}`), start(`{"x": [1], "hooks": [`+own+`, {"type": "prompt"}], "matcher": "y"}`, groupA, groupStart)},
		{"empty group of others", start(group()), start(group(), groupA, groupStart)},
		{"not quite ours", start(group(strings.Replace(stale, " # bahamas", " # bahama", 1), strings.Replace(stale, "bash ", " bash ", 1), `{"command": ["`+commandStart[:4]+`"]}`)),
			start(group(strings.Replace(stale, " # bahamas", " # bahama", 1), strings.Replace(stale, "bash ", " bash ", 1), `{"command": ["bash"]}`), groupA, groupStart)},

		// What others wrote keeps its spelling, also where another one would mean the same.
		{"spelling", `{"n": [1.0, 1E+2, -0, 1e999, 12345678901234567890], "s": "<&>\u003c\/\u00e9é\ud83d\ude00", "\u0061": {"b":{ }}, "A": null, "a ": true}`,
			`{"n": [1.0, 1E+2, -0, 1e999, 12345678901234567890], "s": "<&>\u003c\/\u00e9é\ud83d\ude00", "\u0061": {"b": {}}, "A": null, "a ": true, "hooks": {` + both + `}}`},
		{"escaped keys", `{"h\u006foks": {"Session\u0053tart": [{"hook\u0073": [` + stale + `, ` + own + `]}]}}`,
			`{"h\u006foks": {"Session\u0053tart": [{"hook\u0073": [` + own + `]}, ` + groupA + `, ` + groupStart + `], "PreToolUse": [` + groupBefore + `]}}`},
		{"other spelling of hooks", `{"Hooks": 1}`, `{"Hooks": 1, "hooks": {` + both + `}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, tt.text, tt.want, two())
		})
	}
	for _, tt := range []struct{ name, text, want string }{
		{"all of it", hooksOnly(both), `{}`},
		{"all but the rest", `{"a": 1, "hooks": {` + both + `}, "b": 2}`, `{"a": 1, "b": 2}`},
		{"all but an empty list", hooksOnly(both + `, "Stop": []`), hooksOnly(`"Stop": []`)},
		{"all but others", start(groupOwn, groupA, group(own, entryStart)), hooksOnly(`"SessionStart": [` + groupOwn + `, ` + group(own) + `]`)},
	} {
		t.Run("remove "+tt.name, func(t *testing.T) { check(t, tt.text, tt.want, nil) })
	}
}

// check plans twice: the second time, nothing is left to do.
func check(t *testing.T, text, want string, packages []*wiring.Package) {
	t.Helper()
	r, err := Plan(text, true, packages)
	if err != nil {
		t.Fatal(err)
	}
	if want = indented(t, want); r.Current || r.Text != want {
		t.Errorf("Current is %t; got\n%s\nwant\n%s", r.Current, r.Text, want)
	}
	if again, err := Plan(r.Text, true, packages); err != nil || !again.Current || again.Text != r.Text {
		t.Errorf("the second run gives %+v, %v", again, err)
	}
}

func TestReport(t *testing.T) {
	text := `{"disableAllHooks": true, "hooks": {
		"Stop": [{"matcher": 1, "hooks": [{"type": "prompt", "prompt": "x"}, ` + stale + `]}],
		"SessionStart": [` + groupOwn + `, {"hooks": [{}]}, ` + groupA + `]}}`
	r, err := Plan(text, true, two())
	want := []Entry{{Event: "Stop", Type: "prompt"}, {"SessionStart", "Bash", "command", "echo own"}, {Event: "SessionStart"}}
	if err != nil || !slices.Equal(r.Others, want) || !r.DisableAllHooks {
		t.Errorf("got %+v, %v", r, err)
	}
	for _, text := range []string{`{}`, `{"disableAllHooks": false}`, `{"disableAllHooks": "true"}`, `{"disableallhooks": true}`, `{"a": {"disableAllHooks": true}}`} {
		if r, err := Plan(text, true, nil); err != nil || r.DisableAllHooks {
			t.Errorf("%s: %+v, %v", text, r, err)
		}
	}
	if r, err := Plan(`{"disableAllHooks": true}`, true, nil); err != nil || !r.DisableAllHooks || !r.Current {
		t.Errorf("got %+v, %v", r, err)
	}
}

func TestDefects(t *testing.T) {
	nested := func(n int) string { return `{"a": ` + strings.Repeat("[", n-1) + strings.Repeat("]", n-1) + "}" }
	for _, tt := range []struct{ name, text, want string }{
		{"empty", "", " is empty"},
		{"blank", " \n", " is empty"},
		{"byte order mark", "\ufeff{}", "1: starts with a byte order mark"},
		{"comment", "{\n// x\n}", "2: is not valid JSON"},
		{"comma at the end", "{\"a\": 1,\n}", "1: is not valid JSON"},
		{"comma at the end of a list", "{\"a\": [\n1,]}", "2: is not valid JSON"},
		{"no end", "{\"a\": 1\n", "2: is not valid JSON"},
		{"wrong end", "{\"a\": [1}}", "1: is not valid JSON"},
		{"single quotes", "{'a': 1}", "1: is not valid JSON"},
		{"number", "{\"a\":\n01}", "2: is not valid JSON"},
		{"name is no string", "{1: 1}", "1: is not valid JSON"},
		{"name is an object", "{{}: 1}", "1: is not valid JSON"},
		{"no value", "{\"a\"}", "1: is not valid JSON"},
		{"no UTF-8", "{\"a\": \"\xff\"}", "1: is not valid JSON"},
		{"half a character", `{"a": "\ud83d"}`, "1: is not valid JSON"},
		{"line break in a string", "{\"a\": \"\n\"}", "1: is not valid JSON"},
		{"second value", "{}\n\n{}", "3: has something after the end"},
		{"text after the value", "{}\nx", "2: has something after the end"},
		{"key twice", "{\"a\": 1,\n\"a\": 1}", "2: has the key \"a\" twice"},
		{"key twice, escaped", "{\"a\": 1,\n\n\"\\u0061\": 1}", "3: has the key \"a\" twice"},
		{"key twice, deep", "{\"x\": [{}, {\"y\": {\"a\": 1,\n\"b\": 2, \"a\": 1}}]}", "2: has the key \"a\" twice"},
		{"hooks twice", "{\"hooks\": {},\n\"hook\\u0073\": {}}", "2: has the key \"hooks\" twice"},
		{"too deep", nested(maxDepth + 1), "1: has more than 100 objects and lists"},
		{"much too deep", strings.Repeat("[", 5_000_000), "1: has more than 100"},

		{"list at the top", "\n[]", "2: has to be an object"},
		{"null at the top", "null", "1: has to be an object"},
		{"hooks is a list", "{\"hooks\":\n[]}", "2: hooks has to be an object"},
		{"hooks is null", "{\"hooks\": null}", "1: hooks has to be an object"},
		{"event is an object", "{\"hooks\": {\n\"Stop\": {}}}", "2: hooks.Stop has to be a list"},
		{"group is a string", "{\"hooks\": {\"Stop\": [{\"hooks\": []},\n\n\"x\"]}}", "3: hooks.Stop has to contain only objects"},
		{"group without hooks", "{\"hooks\": {\"Stop\":\n[\n{}]}}", "3: an object in hooks.Stop has to have a list with the name hooks"},
		{"hooks of a group is an object", "{\"hooks\": {\"Stop\": [{\"hooks\": {}}]}}", "1: an object in hooks.Stop has to have a list"},
		{"entry is a string", "{\"hooks\": {\"Stop\": [{\"hooks\": [\n\"x\"]}]}}", "2: the list hooks in hooks.Stop has to contain only objects"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Plan(tt.text, true, two())
			var defects diag.Problems
			if r != nil || !errors.As(err, &defects) || !strings.HasPrefix(err.Error(), Path+":"+tt.want) {
				t.Errorf("got %+v, %v\nwant %s", r, err, tt.want)
			}
		})
	}
	if _, err := Plan(nested(maxDepth), true, nil); err != nil {
		t.Error(err)
	}
}

// Nobody else can put a command into the settings.
func TestUncheckedPackage(t *testing.T) {
	for name, p := range map[string]*wiring.Package{
		"name":    pack("a; b", wiring.Hook{Event: "Stop", Run: "hooks/x"}),
		"file":    pack("a", wiring.Hook{Event: "Stop", Run: "hooks/x; y"}),
		"up":      pack("a", wiring.Hook{Event: "Stop", Run: "hooks/../../x"}),
		"skill":   pack("a", wiring.Hook{Event: "Stop", Run: "skills/a/SKILL.md"}),
		"unnamed": {Name: "a", Harness: wiring.ClaudeCode, Hooks: []wiring.Hook{{Event: "Stop", Run: "hooks/x"}}},
	} {
		if r, err := Plan("{}", true, []*wiring.Package{p}); r != nil || err == nil {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
}

// rest has to see every change that edit must not make.
func TestRest(t *testing.T) {
	const text = `{"a": [1, {"b": "x"}], "c": 2, "hooks": {"Stop": [{"matcher": "m", "hooks": [` + own + `, ` + stale + `, {"type": "prompt"}]}, {"hooks": []}], "SessionStart": [` + groupOwn + `, ` + groupA + `]}}`
	of := func(text string) string {
		v, err := read(text)
		if err != nil {
			t.Fatal(err)
		}
		return rest(v)
	}
	for _, tt := range []struct {
		name, old, new string
		same           bool
	}{
		{"an entry of ours goes", stale + `, `, ``, true},
		{"a group of ours goes", `, ` + groupA, ``, true},
		{"a group of ours comes", groupOwn, groupBefore + `, ` + groupOwn, true},
		{"white space", `": `, "\" :\n", true},
		{"a value", `"x"`, `"y"`, false},
		{"the spelling of a number", `2`, `2.0`, false},
		{"the spelling of a text", `"x"`, `"\u0078"`, false},
		{"the spelling of a key", `"c"`, `"\u0063"`, false},
		{"the order of keys", `"a": [1, {"b": "x"}], "c": 2`, `"c": 2, "a": [1, {"b": "x"}]`, false},
		{"a key goes", `"c": 2, `, ``, false},
		{"an item goes", `1, `, ``, false},
		{"an item moves", `1, {"b": "x"}`, `{"b": "x"}, 1`, false},
		{"another entry goes", own + `, `, ``, false},
		{"entries move", own + `, ` + stale + `, {"type": "prompt"}`, `{"type": "prompt"}, ` + own, false},
		{"an entry moves to another group", `{"type": "prompt"}]}, {"hooks": []}`, stale + `]}, {"hooks": [{"type": "prompt"}]}`, false},
		{"an entry changes", `echo own`, `echo new`, false},
		{"a matcher changes", `"m"`, `"n"`, false},
		{"a matcher goes", `"matcher": "m", `, ``, false},
		{"another group goes", groupOwn + `, `, ``, false},
		{"an empty group goes", `, {"hooks": []}`, ``, false},
		{"an event changes", `"Stop"`, `"Start"`, false},
	} {
		if !strings.Contains(text, tt.old) {
			t.Fatalf("%s: %s is not in the text", tt.name, tt.old)
		}
		if same := of(text) == of(strings.Replace(text, tt.old, tt.new, 1)); same != tt.same {
			t.Errorf("%s: the rest is the same: %t", tt.name, same)
		}
	}
}

// A mistake in edit must not reach the file.
func TestWrongEdit(t *testing.T) {
	const text = `{"a": 1, "b": 20, "hooks": {"Stop": [{"hooks": [` + own + `, {"type": "prompt"}]}]}}`
	entries := func(root *value) []*value { return root.get("hooks").get("Stop").items[0].get("hooks").items }
	for _, tt := range []struct {
		name string
		edit func(*value, []group)
		ok   bool
	}{
		{"right", edit, true},
		{"drops a key", func(root *value, wanted []group) {
			edit(root, wanted)
			root.members = root.members[1:]
		}, false},
		{"moves an entry", func(root *value, wanted []group) {
			edit(root, wanted)
			slices.Reverse(entries(root))
		}, false},
		{"spells a number in another way", func(root *value, wanted []group) {
			edit(root, wanted)
			root.get("b").text = "2e1"
		}, false},
		{"adds nothing", func(*value, []group) {}, false},
		{"adds too little", func(root *value, wanted []group) { edit(root, wanted[1:]) }, false},
		{"writes no JSON", func(root *value, wanted []group) {
			edit(root, wanted)
			root.get("b").text = ""
		}, false},
	} {
		r, err := plan(text, true, two(), tt.edit)
		if tt.ok && (r == nil || err != nil) || !tt.ok && (r != nil || !errors.Is(err, errOthers)) {
			t.Errorf("%s: %+v, %v", tt.name, r, err)
		}
	}
}

// checkPlan checks for any text what has to be true for every one.
func checkPlan(t *testing.T, text string, packages []*wiring.Package) {
	t.Helper()
	r, err := Plan(text, true, packages)
	if err != nil {
		if errors.Is(err, errOthers) || r != nil {
			t.Fatalf("%v, %+v for\n%s", err, r, text)
		}
		return
	}
	if !json.Valid([]byte(text)) {
		t.Fatalf("this is accepted, but not valid:\n%s", text)
	}
	if r.Current && r.Text != text {
		t.Fatalf("a current text is changed from\n%s\nto\n%s", text, r.Text)
	}
	before, ours := without(t, text)
	after, now := without(t, r.Text)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("the rest of\n%s\nis not that of\n%s", text, r.Text)
	}
	var want []string
	for _, p := range packages {
		for _, h := range p.Hooks {
			want = append(want, fmt.Sprintf(`%s: map[hooks:[map[command:bash "$CLAUDE_PROJECT_DIR"/.claude/%s # bahamas shell:bash timeout:%d type:command]]%s]`,
				h.Event, strings.Replace(h.Run, "/", "/"+p.Name+"/", 1), h.Timeout, map[bool]string{true: " matcher:" + h.Matcher}[h.Matcher != ""]))
		}
	}
	slices.Sort(want)
	if r.Current {
		now = ours
	}
	if !slices.Equal(now, want) {
		t.Fatalf("the entries are\n%s\nwant\n%s", strings.Join(now, "\n"), strings.Join(want, "\n"))
	}
	if !r.Current {
		if !strings.HasSuffix(r.Text, "}\n") || strings.HasSuffix(r.Text, "\n\n") {
			t.Fatalf("the end of the text is wrong:\n%s", r.Text)
		}
		again, err := Plan(r.Text, true, packages)
		if err != nil || !again.Current || again.Text != r.Text || !slices.Equal(again.Others, r.Others) {
			t.Fatalf("the second run gives %+v, %v for\n%s", again, err, r.Text)
		}
	}
}

// without is a second implementation of what the settings are without the entries of Bahamas, by another
// parser. It also returns the groups with entries of Bahamas, sorted.
func without(t *testing.T, text string) (rest map[string]any, ours []string) {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	if err := d.Decode(&rest); err != nil {
		t.Fatalf("%v in\n%s", err, text)
	}
	hooks, _ := rest["hooks"].(map[string]any)
	for event, groups := range hooks {
		kept := []any{}
		for _, g := range groups.([]any) {
			g := g.(map[string]any)
			others := []any{}
			whole := fmt.Sprint(event, ": ", g)
			for _, e := range g["hooks"].([]any) {
				command, _ := e.(map[string]any)["command"].(string)
				if !strings.HasPrefix(command, `bash "$CLAUDE_PROJECT_DIR"/.claude/hooks/`) || !strings.HasSuffix(command, " # bahamas") {
					others = append(others, e)
				}
			}
			had := len(g["hooks"].([]any)) > len(others)
			if had {
				ours = append(ours, whole)
			}
			if g["hooks"] = others; !had || len(others) > 0 {
				kept = append(kept, g)
			}
		}
		if hooks[event] = kept; len(kept) == 0 {
			delete(hooks, event)
		}
	}
	if hooks != nil && len(hooks) == 0 {
		delete(rest, "hooks")
	}
	slices.Sort(ours)
	return rest, ours
}

func packageSets() [][]*wiring.Package {
	return [][]*wiring.Package{two(), nil, two()[:1], {pack("tool", wiring.Hook{Event: "Stop", Run: "hooks/start.sh", Timeout: 20})}}
}

// random returns settings with entries of Bahamas and others, in every mixture and with odd spellings.
func random(r *rand.Rand) string {
	pick := func(from ...string) string { return from[r.IntN(len(from))] }
	space := func() string { return pick("", "", " ", "\n", "\t\r\n") }
	list := func(n int, item func() string) string {
		var items []string
		for range r.IntN(n) {
			items = append(items, space()+item()+space())
		}
		return strings.Join(items, ",")
	}
	object := func(members map[string]string) string {
		var all []string
		for _, name := range slices.Sorted(maps.Keys(members)) {
			if members[name] != "" {
				all = append(all, space()+name+space()+":"+space()+members[name])
			}
		}
		r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
		return "{" + strings.Join(all, ",") + space() + "}"
	}
	other := func() string {
		return pick(`1.50`, `-0`, `1E5`, `"<\/\u003e&"`, `"é\u00e9"`, `null`, `[ ]`, `{"a":{},"b":[1,[]]}`, `{ }`, `true`)
	}
	entry := func() string {
		return pick(entryA, entryStart, entryBefore, stale, own, `{}`, `{"type":"prompt","x":`+other()+`}`, strings.Replace(entryStart, "bahamas", `b\u0061hamas`, 1))
	}
	group := func() string {
		if r.IntN(2) == 0 {
			return pick(groupA, groupStart, groupBefore, groupOwn)
		}
		return object(map[string]string{pick(`"hooks"`, `"\u0068ooks"`): "[" + list(4, entry) + "]", `"matcher"`: pick("", `"x"`, other()), `"y"`: pick("", other())})
	}
	event := func() string { return "[" + list(5, group) + "]" }
	optional := func(s string) string { return pick(s, s, "") }
	hooks := object(map[string]string{`"SessionStart"`: optional(event()), pick(`"PreToolUse"`, `"PreTool\u0055se"`): optional(event()), `"Stop"`: optional(event())})
	return object(map[string]string{`"a"`: other(), `"hooks"`: optional(hooks), `"\u007a"`: pick("", other()), `"disableAllHooks"`: pick("", "true", "false")})
}

func TestRandom(t *testing.T) {
	t.Parallel()
	for seed := range uint64(300) {
		text := random(rand.New(rand.NewPCG(seed, 0)))
		for _, packages := range packageSets() {
			if _, err := Plan(text, true, packages); err != nil {
				t.Fatalf("seed %d: %v in\n%s", seed, err, text)
			}
			checkPlan(t, text, packages)
		}
	}
}

func FuzzPlan(f *testing.F) {
	for seed := range uint64(40) {
		f.Add(random(rand.New(rand.NewPCG(seed, 1))), uint8(seed))
	}
	for _, text := range []string{"", "{}", hooksOnly(both), `{"a":1,"\u0061":2}`, "\ufeff{}", `{} {}`, `{"hooks":[]}`, strings.Repeat("[", 200)} {
		f.Add(text, uint8(0))
	}
	sets := packageSets()
	f.Fuzz(func(t *testing.T, text string, set uint8) {
		checkPlan(t, text, sets[int(set)%len(sets)])
	})
}
