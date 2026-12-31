package vocab

import (
	"strings"
	"testing"
)

// The design (§4) fixes this set. Changing it is a decision, not a side effect.
func TestBuiltinHasTheCapabilitiesOfTheDesign(t *testing.T) {
	want := map[string]string{
		"tracker":    "claim set_state link file read comment next release",
		"knowledge":  "ask brief record_convention record_finding retire_rule import_document",
		"codehost":   "open_pr merge_state delete_branch",
		"ci":         "runs status",
		"deployment": "live_revision",
		"workspace":  "create_worktree main_branch remove_worktree",
	}
	v := Builtin()
	if len(v.Groups) != len(want) {
		t.Errorf("there are %d groups, want %d", len(v.Groups), len(want))
	}
	for group, names := range want {
		for _, name := range strings.Fields(names) {
			if _, ok := v.Capability(group + "." + name); !ok {
				t.Errorf("%s.%s is missing", group, name)
			}
		}
		if g := v.Groups[group]; g != nil && len(g.Capabilities) != len(strings.Fields(names)) {
			t.Errorf("%s has %d capabilities, want %s", group, len(g.Capabilities), names)
		}
	}
	for _, role := range []string{"owner", "coordinator", "implementer", "reviewer"} {
		if v.Roles[role] == "" {
			t.Errorf("the role %s is missing", role)
		}
	}
	if len(v.Roles) != 4 {
		t.Errorf("there are %d roles, want 4", len(v.Roles))
	}
}

func TestCapability(t *testing.T) {
	for _, name := range []string{"tracker", "tracker.", "tracker.nope", "nope.claim", "tracker.claim.note", ""} {
		if _, ok := Builtin().Capability(name); ok {
			t.Errorf("%q is found", name)
		}
	}
	c, ok := Builtin().Capability("tracker.set_state")
	if !ok || strings.Join(c.Args["state"], " ") != "in_progress review done blocked" {
		t.Errorf("tracker.set_state is %+v", c)
	}
	if v, ok := c.Args["ticket"]; !ok || v != nil {
		t.Errorf("ticket is %v, want any text", v)
	}
	if !HasNote(c.Notes, "merge_guard") || !HasNote(c.Notes, "x_ours") || HasNote(c.Notes, "nope") {
		t.Error("HasNote does not follow the vocabulary")
	}
}

func TestParseRejects(t *testing.T) {
	tests := map[string]struct{ text, want string }{
		"unknown key":         {"[a]\nabout = 'x'\nnope = 1", "unknown key nope"},
		"no description":      {"[a]\n", "about is missing"},
		"reserved group":      {"[roles2]\nabout='x'\n[param]\nabout='x'", "not a possible group name"},
		"reserved capability": {"[a]\nabout='x'\n[a.capability.note]\nabout='x'", "not a possible capability name"},
		"private note":        {"[a]\nabout='x'\nnotes={x_a='x'}", "not a possible note key"},
		"empty note":          {"[a]\nabout='x'\nnotes={b=''}", "note b has no description"},
		"wrong argument":      {"[a]\nabout='x'\n[a.capability.b]\nabout='x'\nargs={c='number'}", `must be "text" or a list`},
		"empty value list":    {"[a]\nabout='x'\n[a.capability.b]\nabout='x'\nargs={c=[]}", `must be "text" or a list`},
		"required unknown":    {"[a]\nabout='x'\n[a.capability.b]\nabout='x'\nrequired=['c']", "required argument c is not in args"},
		"not TOML":            {"[a", "v.toml:1"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Parse("v.toml", []byte(tt.text))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error is %v, want %q", err, tt.want)
			}
		})
	}
}
