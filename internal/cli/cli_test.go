package cli

import (
	"bytes"
	"errors"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	const digest = `^bahamas-package 0\nfiles 0\.1\.0 claude-code\n[0-9a-f]{64}  hooks/open-tickets\.sh\n[0-9a-f]{64}  skills/new-ticket/SKILL\.md\n[0-9a-f]{64}  wiring\.toml\n$`
	const versionPattern = `^bahamas \S+ \(go\S+.*, \w+/\w+\)\n$`
	tests := []struct {
		name   string
		args   []string
		code   int
		stdout string // regular expression; empty means no output
		stderr string
	}{
		{"version", []string{"version"}, 0, versionPattern, ""},
		{"version flag", []string{"--version"}, 0, versionPattern, ""},
		{"version with argument", []string{"version", "x"}, 2, "", `takes no arguments`},
		{"help", []string{"help"}, 0, `(?s)^Usage: bahamas.*\n  adapter check DIR .*\n  adapter digest DIR .*\n  --signer "KEY" .*\n  --harness NAME `, ""},
		{"help flag", []string{"--help"}, 0, `^Usage: bahamas`, ""},
		{"short help flag", []string{"-h"}, 0, `^Usage: bahamas`, ""},
		{"adapter check", []string{"adapter", "check", "../../examples/adapters/files"}, 0,
			`(?s)files is valid: files 0\.1\.0\..*  tracker: claim, comment.*Private notes.*tracker\.note\.x_numbering.*does not prove that a call works`, ""},
		{"adapter check with a package", []string{"adapter", "check", "../../examples/adapters/files/"}, 0,
			`(?s)\nIt has a package for claude-code: version 0\.1\.0, files: 2\.\n  hook: SessionStart runs hooks/open-tickets\.sh\n  skill: new-ticket\nThis check`, ""},
		{"adapter check of a built-in", []string{"adapter", "check", "builtin:git"}, 0, `builtin:git is valid`, ""},
		{"adapter check finds defects", []string{"adapter", "check", "testdata/broken"}, 1,
			`(?s)^testdata/broken/adapter\.toml: capability is missing.*:2: name must be.*\ntestdata/broken is not valid\. Defects: 3\.\n$`, ""},
		{"adapter check without adapter", []string{"adapter", "check", "testdata"}, 2, "", `testdata/adapter\.toml does not exist`},
		{"adapter check without directory", []string{"adapter", "check"}, 2, "", `bahamas adapter check DIR`},
		{"adapter check help", []string{"adapter", "check", "--help"}, 0, `^Usage: bahamas`, ""},
		{"adapter check with unknown flag", []string{"adapter", "check", "a", "--harness", "x"}, 2, "", `adapter check: .*-harness`},
		{"adapter", []string{"adapter"}, 2, "", `bahamas adapter check DIR`},
		{"adapter digest", []string{"adapter", "digest", "../../examples/adapters/files"}, 0, digest, ""},
		{"adapter digest with harness", []string{"adapter", "digest", "../../examples/adapters/files", "--harness", "claude-code"}, 0, digest, ""},
		{"adapter digest with harness first", []string{"adapter", "digest", "--harness=claude-code", "../../examples/adapters/files"}, 0, digest, ""},
		{"adapter digest with unknown harness", []string{"adapter", "digest", "../../examples/adapters/files", "--harness", "nope"}, 2, "", `"nope".*there are claude-code`},
		{"adapter digest with empty harness", []string{"adapter", "digest", "../../examples/adapters/files", "--harness="}, 2, "", `there are claude-code`},
		{"adapter digest of a built-in", []string{"adapter", "digest", "builtin:git"}, 2, "", `builtin:git has no package`},
		{"adapter digest without adapter", []string{"adapter", "digest", "testdata"}, 2, "", `testdata/adapter\.toml does not exist`},
		{"adapter digest of a defective adapter", []string{"adapter", "digest", "testdata/broken"}, 2, "", `testdata/broken/adapter\.toml:2: name must be`},
		{"adapter digest without directory", []string{"adapter", "digest"}, 2, "", `bahamas adapter digest DIR`},
		{"adapter digest of two directories", []string{"adapter", "digest", "a", "b"}, 2, "", `bahamas adapter digest DIR`},
		{"adapter digest with unknown flag", []string{"adapter", "digest", "a", "--signer", "x"}, 2, "", `-signer`},
		{"adapter digest help", []string{"adapter", "digest", "--help"}, 0, `^Usage: bahamas`, ""},
		{"no command", nil, 2, "", `^Usage: bahamas`},
		{"unknown command suggests sync", []string{"snyc"}, 2, "", `unknown command "snyc"; did you mean "sync"\?`},
		{"unknown command suggests check", []string{"chek"}, 2, "", `unknown command "chek"; did you mean "check"\?`},
		{"unknown command without suggestion", []string{"qqqq"}, 2, "", `unknown command "qqqq"; see bahamas help`},
		{"unknown flag suggests help flag", []string{"--hlep"}, 2, "", `unknown command "--hlep"; did you mean "--help"\?`},
		{"unknown short flag", []string{"-v"}, 2, "", `unknown command "-v"; see bahamas help`},
		{"adapter unknown command suggests check", []string{"adapter", "chek"}, 2, "", `adapter: unknown command "chek"; did you mean "check"\?`},
		{"adapter unknown command without suggestion", []string{"adapter", "qqqq"}, 2, "", `write it as: bahamas adapter check DIR`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tt.args, &stdout, &stderr); code != tt.code {
				t.Errorf("exit code %d, want %d", code, tt.code)
			}
			match(t, "stdout", stdout.String(), tt.stdout)
			match(t, "stderr", stderr.String(), tt.stderr)
		})
	}
}

func TestSuggest(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		candidates []string
		want       string
	}{
		{"one letter left out", "chek", commands, "check"},
		{"one letter too many", "initt", commands, "init"},
		{"one letter replaced", "adaptor", commands, "adapter"},
		{"two letters swapped", "snyc", commands, "sync"},
		{"a flag", "--hlep", commands, "--help"},
		{"lint is not init", "lint", commands, ""},
		{"edit is not init", "edit", commands, ""},
		{"exit is not init", "exit", commands, ""},
		{"two letters left out", "che", commands, ""},
		{"two letters too many", "checked", commands, ""},
		{"-v is not -h", "-v", commands, ""},
		{"-V is not -h", "-V", commands, ""},
		{"-x is not -h", "-x", commands, ""},
		{"candidate of two letters", "ax", []string{"ab"}, ""},
		{"candidate of three letters", "abx", []string{"abc"}, "abc"},
		{"exact", "check", commands, "check"},
		{"too far from every command", "qqqq", commands, ""},
		{"empty input", "", commands, ""},
		{"very short input", "a", commands, ""},
		{"tie goes to the first candidate", "xelp", []string{"help", "kelp"}, "help"},
		{"no candidates", "chek", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := suggest(tt.input, tt.candidates); got != tt.want {
				t.Errorf("suggest(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestWithinOneEdit(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"", "", true},
		{"a", "", true},
		{"ab", "", false},
		{"aab", "ab", true},
		{"abab", "abba", true},
		{"abcd", "badc", false}, // two swaps
		{"abc", "cba", false},   // not neighbours
		{"ab", "ca", false},     // half a swap
		{"kitten", "sitting", false},
		{"häh", "hah", true}, // counted in runes, not bytes
	}
	for _, tt := range tests {
		if got := withinOneEdit(tt.a, tt.b); got != tt.want {
			t.Errorf("withinOneEdit(%q, %q) = %t, want %t", tt.a, tt.b, got, tt.want)
		}
		if got := withinOneEdit(tt.b, tt.a); got != tt.want {
			t.Errorf("withinOneEdit(%q, %q) = %t, want %t", tt.b, tt.a, got, tt.want)
		}
	}
}

// A command that is missing from its list must not work, so that nobody can forget to add it there.
func TestOnlyListedCommandsWork(t *testing.T) {
	savedCommands, savedAdapterCommands := commands, adapterCommands
	defer func() { commands, adapterCommands = savedCommands, savedAdapterCommands }()

	var stdout, stderr bytes.Buffer
	adapterCommands = nil
	if code := Run([]string{"adapter", "check", "builtin:git"}, &stdout, &stderr); code != exitError {
		t.Errorf("adapter check works without being in adapterCommands: exit code %d", code)
	}
	match(t, "stderr", stderr.String(), `write it as: bahamas adapter check DIR`)

	stderr.Reset()
	commands = nil
	if code := Run([]string{"version"}, &stdout, &stderr); code != exitError {
		t.Errorf("version works without being in commands: exit code %d", code)
	}
	match(t, "stderr", stderr.String(), `unknown command "version"; see bahamas help`)
	match(t, "stdout", stdout.String(), "")
}

func match(t *testing.T, stream, got, pattern string) {
	t.Helper()
	if pattern == "" {
		if got != "" {
			t.Errorf("%s is %q, want nothing", stream, got)
		}
		return
	}
	if !regexp.MustCompile(pattern).MatchString(got) {
		t.Errorf("%s is %q, want a match for %q", stream, got, pattern)
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestRunReportsFailedWrite(t *testing.T) {
	var stderr bytes.Buffer
	if code := Run([]string{"version"}, brokenWriter{}, &stderr); code != 2 {
		t.Errorf("exit code %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "disk full") {
		t.Errorf("stderr is %q, want the write error", stderr.String())
	}
}

func TestModuleVersion(t *testing.T) {
	with := func(v string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: v}}
	}
	tests := []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{"no build information", nil, "devel"},
		{"no version", with(""), "devel"},
		{"unstamped build", with("(devel)"), "devel"},
		{"release", with("v0.1.0"), "v0.1.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := moduleVersion(tt.info); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
