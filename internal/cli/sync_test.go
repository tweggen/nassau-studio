package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/target"
)

const examples = "../../examples/"

func run(args ...string) (code int, stdout, stderr string) {
	var out, err bytes.Buffer
	code = Run(args, &out, &err)
	return code, out.String(), err.String()
}

func example(command, binding, out string, more ...string) []string {
	return append([]string{command, "--process", examples + "process", "--binding", examples + "bindings/" + binding + ".toml", "--out", out}, more...)
}

func edit(t *testing.T, name string, change func(string) string) {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(change(string(data))), 0o644); err != nil {
		t.Fatal(err)
	}
}

func to(s string) func(string) string { return func(string) string { return s } }

// The outputs in examples/output are current. To accept a change, run for each binding:
//
//	bahamas sync --process examples/process --binding examples/bindings/bare.toml --out examples/output/bare \
//	  --target agents-md --target claude-md --target cursor-rules --tags website,translations --outputs-only
func TestExampleOutput(t *testing.T) {
	for _, binding := range []string{"bare", "files"} {
		args := example("check", binding, examples+"output/"+binding, "--tags", "website,translations", "--outputs-only")
		for _, name := range target.Names {
			args = append(args, "--target", name)
		}
		if code, stdout, stderr := run(args...); code != 0 || stderr != "" {
			t.Errorf("%s: exit code %d\n%s%s", binding, code, stdout, stderr)
		}
	}
}

func TestFirstRunAndHandEdits(t *testing.T) {
	dir := t.TempDir()
	const all = "--target=claude-md --target=agents-md"
	do := func(command string, want int, contains ...string) string {
		t.Helper()
		code, stdout, stderr := run(example(command, "bare", dir, strings.Fields(all)...)...)
		if code != want || stderr != "" {
			t.Fatalf("%s: exit code %d, want %d\n%s%s", command, code, want, stdout, stderr)
		}
		for _, s := range contains {
			if !strings.Contains(stdout, s) {
				t.Errorf("%s does not say %q:\n%s", command, s, stdout)
			}
		}
		return stdout
	}
	claude, agents, process := filepath.Join(dir, "CLAUDE.md"), filepath.Join(dir, "AGENTS.md"), filepath.Join(dir, "LIGHTHOUSE-PROCESS.md")

	do("check", 1, "AGENTS.md does not exist", "LIGHTHOUSE-PROCESS.md does not exist", "create CLAUDE.md", "bahamas sync --process")
	do("sync", 1, "AGENTS.md is written", "LIGHTHOUSE-PROCESS.md is written", "create CLAUDE.md with this line", "\n@LIGHTHOUSE-PROCESS.md\n")
	if _, err := os.Stat(claude); err == nil {
		t.Error("sync created CLAUDE.md, which it does not own")
	}
	if out := do("check", 1, "create CLAUDE.md"); strings.Contains(out, "bahamas sync") {
		t.Errorf("check offers sync, which cannot help:\n%s", out)
	}
	edit(t, claude, to("Read @LIGHTHOUSE-PROCESS.md first.\n"))
	do("check", 0)
	do("sync", 0, "AGENTS.md is current", "LIGHTHOUSE-PROCESS.md is current")

	// A hand edit
	edit(t, process, func(s string) string { return strings.Replace(s, "Every change starts", "No change starts", 1) })
	do("check", 1, "LIGHTHOUSE-PROCESS.md is not what", "-- No change starts", "+- Every change starts")
	do("sync", 0, "LIGHTHOUSE-PROCESS.md is written")
	do("check", 0)

	// CRLF is no difference, and sync leaves such files alone.
	edit(t, process, func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") })
	do("check", 0)
	do("sync", 0, "LIGHTHOUSE-PROCESS.md is current")

	// Own text in AGENTS.md stays; a missing marker is found.
	edit(t, agents, func(s string) string { return "# Mine\n\n" + s + "\nMine too.\n" })
	do("check", 0)
	edit(t, agents, func(s string) string { return strings.Replace(s, "<!-- bahamas:process-end -->", "", 1) })
	do("check", 1, "exactly one pair of markers", "bahamas sync")
	before, _ := os.ReadFile(agents)
	do("sync", 1, "exactly one pair of markers")
	if after, _ := os.ReadFile(agents); !bytes.Equal(before, after) {
		t.Error("sync changed an AGENTS.md without markers")
	}

	// The import has gone.
	edit(t, claude, to("`@LIGHTHOUSE-PROCESS.md`\n"))
	do("check", 1, "add this line to CLAUDE.md")
}

func TestErrorChangesNothing(t *testing.T) {
	dir := t.TempDir()
	// The second target cannot be written.
	if err := os.MkdirAll(filepath.Join(dir, "LIGHTHOUSE-PROCESS.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		args []string
		want string
	}{
		"a directory in the way": {example("sync", "bare", dir, "--target", "agents-md", "--target", "claude-md"), "LIGHTHOUSE-PROCESS.md"},
		"unknown tag":            {example("sync", "bare", dir, "--target", "agents-md", "--tags", "nope"), "has no tag nope"},
		"a profile too much":     {example("sync", "bare", dir, "--target", "agents-md", "--profile", "x"), `the process lighthouse has no profiles, but the profile "x" is chosen`},
		"missing overlay":        {example("sync", "bare", dir, "--target", "agents-md", "--overlay", dir), "/overlay.toml: the file does not exist"},
		"the same overlay twice": {example("sync", "bare", dir, "--target", "agents-md", "--overlay", examples+"overlays/security", "--overlay", examples+"overlays/security/"), "has the same name, security"},
		"unknown parameter":      {example("sync", "bare", dir, "--target", "agents-md", "--param", "github.nope=x"), "params.github.nope is not a parameter"},
		"missing binding":        {example("sync", "nope", dir, "--target", "agents-md"), "nope.toml does not exist"},
		"missing process":        {[]string{"sync", "--process", dir, "--binding", examples + "bindings/bare.toml", "--out", dir, "--target", "agents-md"}, "process.toml"},
		"out is a file":          {example("sync", "bare", examples+"process/process.toml", "--target", "agents-md"), "is not a directory"},
		"missing out":            {example("sync", "bare", filepath.Join(dir, "nope"), "--target", "agents-md"), "nope"},
	} {
		code, stdout, stderr := run(tt.args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, tt.want) || !strings.Contains(stderr, "nothing was written") {
			t.Errorf("%s: exit code %d\n%s%s", name, code, stdout, stderr)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Errorf("%s: the directory has %v (%v)", name, entries, err)
		}
	}
}

// The link leads nowhere, which only shows when the file is written.
func TestFailedWrite(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink("nowhere", filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	code, stdout, stderr := run(example("sync", "bare", dir, "--target", "agents-md", "--target", "claude-md")...)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "nothing was written") {
		t.Errorf("exit code %d\n%s%s", code, stdout, stderr)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("the directory has %v (%v)", entries, err)
	}
}

func TestSyncArguments(t *testing.T) {
	dir := t.TempDir()
	for name, tt := range map[string]struct {
		args []string
		want string
	}{
		"no process":     {[]string{"check", "--outputs-only"}, "--process DIR is missing"},
		"no manifest":    {[]string{"sync"}, ".bahamas.toml does not exist; create it, or name a process and a binding with --process"},
		"source":         {example("sync", "bare", dir, "--target", "claude-md", "--source", "x"), "cannot be used with --target"},
		"digests":        {example("check", "bare", dir, "--target", "claude-md", "--digests-only"), "cannot be used with --target"},
		"digests, sync":  {[]string{"sync", "--digests-only"}, "--digests-only belongs to check"},
		"digests, clone": {[]string{"check", "--digests-only", "--source", "x"}, "cannot be used with --source"},
		"offline":        {example("sync", "bare", dir, "--target", "claude-md", "--offline"), "cannot be used with --target"},
		"offline, clone": {[]string{"sync", "--offline", "--source", "x"}, "--offline cannot be used with --source"},
		"offline, short": {[]string{"check", "--offline", "--digests-only"}, "--offline cannot be used with"},
		"upgrade":        {[]string{"upgrade", "--offline"}, "-offline"},
		"check, nothing": {[]string{"check"}, ".bahamas.toml does not exist; create it, or name a process"},
		"one argument":   {[]string{"sync", "--outputs-only"}, "--process DIR is missing"},
		"no binding":     {[]string{"check", "--process", "x"}, "--binding FILE is missing"},
		"no target":      {example("sync", "bare", dir), "--target NAME is missing"},
		"unknown target": {example("sync", "bare", dir, "--target", "claude"), "there are agents-md, claude-md, cursor-rules"},
		"unknown flag":   {[]string{"sync", "--nope"}, "nope"},
		"extra argument": {example("sync", "bare", dir, "--target", "claude-md", "x"), `unexpected argument "x"`},
		"empty tag":      {example("sync", "bare", dir, "--target", "claude-md", "--tags", "a,"), "a tag is empty"},
		"bad parameter":  {example("sync", "bare", dir, "--param", "x"), "ADAPTER.NAME=VALUE"},
		"profile":        {[]string{"sync", "--profile", "x"}, "--process DIR is missing"},
		"no profile":     {example("sync", "bare", dir, "--target", "claude-md", "--profile", ""), "it needs a name"},
		"profile, clone": {[]string{"check", "--profile", "x", "--source", "y"}, "cannot be used with --profile"},
		"overlay":        {[]string{"sync", "--overlay", "x"}, "--process DIR is missing"},
		"no overlay":     {example("sync", "bare", dir, "--target", "claude-md", "--overlay="), "it needs a directory"},
		"upgrade, too":   {[]string{"upgrade", "--overlay", "x"}, "-overlay"},
		"twice":          {example("sync", "bare", dir, "--param", "a.b=1", "--param", "a.b=2"), "a.b is given twice"},
	} {
		if code, stdout, stderr := run(tt.args...); code != 2 || stdout != "" || !strings.Contains(stderr, tt.want) {
			t.Errorf("%s: exit code %d\n%s%s", name, code, stdout, stderr)
		}
	}
	if code, stdout, _ := run("sync", "--help"); code != 0 || !strings.HasPrefix(stdout, "Usage:") {
		t.Errorf("--help: %d, %q", code, stdout)
	}
}

func TestParameterAndWarning(t *testing.T) {
	dir := t.TempDir()
	code, _, stderr := run(example("sync", "bare", dir, "--target", "agents-md", "--target", "cursor-rules", "--param", "github.repo=o/other")...)
	if code != 0 || !strings.Contains(stderr, "warning: the targets agents-md and cursor-rules") {
		t.Errorf("exit code %d, %s", code, stderr)
	}
	data, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil || !strings.Contains(string(data), "--repo o/other") || strings.Contains(string(data), "example/lighthouse") {
		t.Errorf("the parameter is not used (%v)", err)
	}
}

func TestQuoted(t *testing.T) {
	if got := quoted([]string{"--out", "a b", "it's", "x/y.z", ""}); got != ` --out 'a b' 'it'\''s' x/y.z ''` {
		t.Errorf("got%s", got)
	}
}
