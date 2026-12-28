package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	fence    = regexp.MustCompile("(?ms)^```(\\w+)\n(.*?)^```$")
	fileName = regexp.MustCompile("(?m)^`([^`]+)`:\n\n\\z")
	commitID = regexp.MustCompile(`commit [0-9a-f]{12}\b`)
	exitCode = regexp.MustCompile("(?s)^.*?exit code is ([0-9])")
)

// guide does what a guide tells its reader. A block after a line such as "`process/process.md`:" is
// written to that file. A bash block that starts with bahamas is run; the text block after it is
// what it prints, and the text up to the next block says its exit code. Other blocks are for the
// reader. The guide has to have this many files and commands, so that none is overlooked.
func guide(t *testing.T, text string, files, commands int) {
	t.Helper()
	printed, code, pending := "", 0, ""
	blocks := fence.FindAllStringSubmatchIndex(text, -1)
	for i, at := range blocks {
		language, body := text[at[2]:at[3]], text[at[4]:at[5]]
		name := fileName.FindStringSubmatch(text[:at[0]])
		if pending != "" && language != "text" {
			t.Fatalf("the guide does not say what this prints: %s", pending)
		}
		switch {
		case name != nil:
			file := filepath.FromSlash(name[1])
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			files--
		case language == "bash" && strings.HasPrefix(body, "bahamas "):
			var stdout, stderr string
			code, stdout, stderr = run(strings.Fields(body)[1:]...)
			printed, pending = stdout+stderr, body
			commands--
		case language == "text":
			if pending == "" {
				t.Fatalf("no command prints this:\n%s", body)
			}
			if hide := func(s string) string { return commitID.ReplaceAllString(s, "commit") }; hide(printed) != hide(body) {
				t.Errorf("the guide prints\n%s\nand the command\n%s", body, printed)
			}
			end := len(text)
			if i+1 < len(blocks) {
				end = blocks[i+1][0]
			}
			if said := exitCode.FindStringSubmatch(text[at[1]:end]); said == nil || said[1] != strconv.Itoa(code) {
				t.Errorf("the exit code is %d, and the guide does not say so after: %s", code, pending)
			}
			pending = ""
		}
	}
	if pending != "" || files != 0 || commands != 0 {
		t.Errorf("without output: %q; files left: %d; commands left: %d", pending, files, commands)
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
	start, shared, ok := strings.Cut(start, "\n## 6. ")
	if !ok {
		t.Fatal("the guide has no step 6")
	}
	guide(t, start, 4, 2)

	// In step 6 the process gets a repository of its own. git finds it on the server of this test.
	shares := newSource(t, ".")
	config := os.Getenv("GIT_CONFIG_GLOBAL")
	edit(t, config, func(s string) string {
		return s + "[url \"" + shares.server.URL + "/source\"]\n	insteadOf = https://github.com/example/process\n"
	})
	guide(t, shared, 1, 2)
	guide(t, adapter, 3, 3)

	// Step 7 says how the new adapter gets into the repository of the process.
	if code, _, _ := run("check"); code != 1 {
		t.Errorf("check with the old lock: exit code %d", code)
	}
	if err := os.CopyFS(filepath.Join(shares.source, "adapters"), os.DirFS("adapters")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("bindings/beacon.toml")
	if err != nil {
		t.Fatal(err)
	}
	edit(t, filepath.Join(shares.source, "bindings", "beacon.toml"), to(string(data)))
	shares.commit()
	shares.replace(".bahamas.toml", "github.toml", "beacon.toml")
	if code, stdout, stderr := run("upgrade"); code != 0 || !strings.Contains(stdout, "HARBOUR-PROCESS.md is current") {
		t.Errorf("upgrade to the new binding: %d\n%s%s", code, stdout, stderr)
	}

	out, err := os.ReadFile("HARBOUR-PROCESS.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "beacon take <ticket>") || strings.Contains(string(out), "gh issue") {
		t.Errorf("the new adapter is not used everywhere:\n%s", out)
	}
}
