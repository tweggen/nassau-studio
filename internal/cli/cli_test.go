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
		{"help", []string{"help"}, 0, `^Usage: bahamas`, ""},
		{"help flag", []string{"--help"}, 0, `^Usage: bahamas`, ""},
		{"short help flag", []string{"-h"}, 0, `^Usage: bahamas`, ""},
		{"no command", nil, 2, "", `^Usage: bahamas`},
		{"unknown command", []string{"snyc"}, 2, "", `unknown command "snyc"`},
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
