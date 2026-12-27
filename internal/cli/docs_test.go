package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	fence    = regexp.MustCompile("(?ms)^```(\\w+)\n(.*?)^```$")
	fileName = regexp.MustCompile("`([^`]+)`:\n\n$")
)

// guide does what a guide tells its reader. A block after a line such as "`process/process.md`:" is
// written to that file. A bash block that starts with bahamas is run, the text block after it is
// what it prints, and codes are the exit codes in this order. All other blocks are for the reader.
func guide(t *testing.T, text string, codes ...int) {
	t.Helper()
	printed, files := "", 0
	pending := false
	for _, at := range fence.FindAllStringSubmatchIndex(text, -1) {
		language, body := text[at[2]:at[3]], text[at[4]:at[5]]
		name := fileName.FindStringSubmatch(text[:at[0]])
		switch {
		case name != nil:
			if err := os.MkdirAll(filepath.Dir(filepath.FromSlash(name[1])), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.FromSlash(name[1]), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			files++
		case language == "bash" && strings.HasPrefix(body, "bahamas "):
			if pending || len(codes) == 0 {
				t.Fatalf("no output or no exit code is given before or for: %s", body)
			}
			code, stdout, stderr := run(strings.Fields(body)[1:]...)
			if code != codes[0] {
				t.Fatalf("%s exits with %d, want %d\n%s%s", body, code, codes[0], stdout, stderr)
			}
			printed, codes, pending = stdout+stderr, codes[1:], true
		case language == "text" && pending:
			if printed != body {
				t.Errorf("the guide prints\n%s\nand the command\n%s", body, printed)
			}
			pending = false
		}
	}
	if pending || len(codes) > 0 || files == 0 {
		t.Errorf("not everything was used: output pending %v, exit codes left %v, %d files", pending, codes, files)
	}
}

// The second guide goes on with the files of the first.
func TestGuides(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join("..", "..", "docs", name))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
	start, adapter := read("getting-started.md"), read("writing-an-adapter.md")
	t.Chdir(t.TempDir())
	guide(t, start, exitProblem, exitOK)
	guide(t, adapter, exitProblem, exitOK, exitOK)

	out, err := os.ReadFile("HARBOUR-PROCESS.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "beacon take <ticket>") || strings.Contains(string(out), "gh issue") {
		t.Errorf("the new adapter is not used everywhere:\n%s", out)
	}
}
