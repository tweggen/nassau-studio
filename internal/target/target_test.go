package target

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHasImport(t *testing.T) {
	tests := []struct {
		name, text string
		want       bool
	}{
		{"alone", "@P.md\n", true},
		{"with ./", "@./P.md", true},
		{"in a sentence", "Read @P.md first.", true},
		{"after a byte order mark", "\ufeff@P.md", true},
		{"with CRLF", "a\r\n@P.md\r\nb", true},
		{"after a code span", "`x` @P.md", true},
		{"after a code block", "```\nx\n```\n@P.md", true},
		{"after a comment", "<!-- x -->\n@P.md", true},
		{"indented in a paragraph", "a\n    @P.md", true},
		{"after a lone backtick", "a ` b\n\n@P.md `", true},

		{"after a comment mark in a code span", "Starts with `<!--`.\n\n@P.md", true},
		{"after a comment mark in a sentence", "Starts with <!--.\n\n@P.md", true},
		{"between tags with blank lines", "<rules>\n\n@P.md\n\n</rules>", true},
		{"after a block of HTML", "<pre>\n\nx\n</pre>\n@P.md", true},
		{"after a comment in a sentence", "a <!-- b --> @P.md", true},
		{"after a heading", "# a\n@P.md", true},

		{"in a block of HTML", "<rules>\n@P.md\n</rules>", false},
		{"in a block of HTML after a closing tag", "</div>\n@P.md", false},
		{"in pre, after a blank line", "<PRE>\n\n@P.md\n\n</PRE>", false},
		{"in a comment in a sentence", "a <!-- @P.md --> b", false},
		{"in an indented block after a heading", "# a\n    @P.md", false},
		{"empty", "", false},
		{"another file", "@P.md.bak @docs/P.md @p.md", false},
		{"with a full stop", "Read @P.md.", false},
		{"in a word", "x@P.md", false},
		{"only mentioned", "P.md", false},
		{"in a code span", "`@P.md`", false},
		{"in a longer code span", "`` a ` @P.md ``", false},
		{"in a code span over two lines", "`a\n@P.md b`", false},
		{"right after a code span", "`a`@P.md", false},
		{"in a code block", "```\n@P.md\n```", false},
		{"in a block with another fence in it", "````\n```\n@P.md\n````", false},
		{"in a block with tildes", "~~~ text\n@P.md\n~~~", false},
		{"in a block that a no-break space keeps open", "```\nx\n```\u00a0\n@P.md\n", false},
		{"in a block that is not closed", "```\n@P.md", false},
		{"in an indented block", "a\n\n    @P.md\n", false},
		{"in the second line of one", "\tx\n\t@P.md\n", false},
		{"in a comment", "<!-- @P.md -->", false},
		{"in a comment with a blank line", "<!--\n\n@P.md\n\n-->", false},
	}
	for _, tt := range tests {
		if got := hasImport(tt.text, "P.md"); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

var process = Process{Name: "p", Version: "1.0.0", Title: `The "P"`, Output: "P.md", Binding: "b", Text: "# P\n\ntext\n"}

func plan(t *testing.T, name, file, text string) File {
	t.Helper()
	f, err := Plan(name, process, false, func(path string) (string, bool, error) {
		return text, path == file, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAgents(t *testing.T) {
	const (
		first  = "<!-- bahamas:process-begin process p 1.0.0, binding b. Do not edit up to process-end; change the source and run bahamas sync. -->"
		filled = first + "\n\n# P\n\ntext\n\n<!-- bahamas:process-end -->"
		empty  = "<!-- bahamas:process-begin -->\n<!-- bahamas:process-end -->"
	)
	if f := plan(t, AgentsMD, "", ""); f.Want != filled+"\n" || f.Todo != "" {
		t.Errorf("without a file: %+v", f)
	}
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	for name, tt := range map[string]struct{ text, want string }{
		"alone":              {empty, filled},
		"in the middle":      {"a\n" + empty + "\nb  \n", "a\n" + filled + "\nb  \n"},
		"old content":        {"a\n<!-- bahamas:process-begin x -->\nold\n<!-- bahamas:process-end -->\n\nb", "a\n" + filled + "\n\nb"},
		"indented":           {"  <!-- bahamas:process-begin -->\n  <!-- bahamas:process-end -->\n", filled + "\n"},
		"CRLF":               {crlf("a\n" + empty + "\nb\n"), crlf("a\n" + filled + "\nb\n")},
		"mixed line ends":    {"a\r\n" + empty + "\nb\r\n", "a\r\n" + filled + "\nb\r\n"},
		"byte order mark":    {"\ufeff" + empty + "\n", "\ufeff" + filled + "\n"},
		"already up to date": {"a\n" + filled + "\nb\n", "a\n" + filled + "\nb\n"},
	} {
		if f := plan(t, AgentsMD, "AGENTS.md", tt.text); f.Want != tt.want || f.Blocked || f.Todo != "" {
			t.Errorf("%s: got %q\nwant %q", name, f.Want, tt.want)
		}
	}
	for name, tt := range map[string]struct{ text, todo string }{
		"no markers":        {"a\n", "has no markers"},
		"empty file":        {"", "has no markers"},
		"in a sentence":     {"see <!-- bahamas:process-begin -->\n", "has no markers"},
		"no end":            {"<!-- bahamas:process-begin -->\n", "exactly one pair"},
		"no begin":          {"<!-- bahamas:process-end -->\n", "exactly one pair"},
		"wrong order":       {"<!-- bahamas:process-end -->\n<!-- bahamas:process-begin -->\n", "exactly one pair"},
		"two pairs":         {empty + "\n" + empty + "\n", "exactly one pair"},
		"two begins":        {"<!-- bahamas:process-begin -->\n<!-- bahamas:process-begin -->\n", "exactly one pair"},
		"three marks":       {empty + "\n<!-- bahamas:process-end -->\n", "exactly one pair"},
		"begin not closed":  {"<!-- bahamas:process-begin\n<!-- bahamas:process-end -->\n", "exactly one pair"},
		"text after a mark": {"<!-- bahamas:process-begin --> x\n<!-- bahamas:process-end -->\n", "exactly one pair"},
	} {
		if f := plan(t, AgentsMD, "AGENTS.md", tt.text); !f.Blocked || !strings.Contains(f.Todo, tt.todo) || f.Want != "" {
			t.Errorf("%s: %+v", name, f)
		}
	}
	bad := process
	bad.Text = "```\n<!-- bahamas:process-end -->\n```\n"
	if _, err := Plan(AgentsMD, bad, false, func(string) (string, bool, error) { return "", false, nil }); err == nil {
		t.Error("a text with a marker is accepted")
	}
}

func TestOwnedFiles(t *testing.T) {
	f := plan(t, CursorRules, "", "")
	if want := "---\ndescription: \"The \\\"P\\\"\"\nalwaysApply: true\n---\n\n<!-- Compiled by bahamas: process p 1.0.0, binding b."; f.Path != ".cursor/rules/p.mdc" || !strings.HasPrefix(f.Want, want) || !strings.HasSuffix(f.Want, "\n\n# P\n\ntext\n") {
		t.Errorf("%s: %q", f.Path, f.Want)
	}
	f = plan(t, ClaudeMD, "", "")
	if f.Path != "P.md" || !strings.HasPrefix(f.Want, "<!-- Compiled by bahamas:") || !strings.Contains(f.Todo, "create CLAUDE.md") || f.Blocked {
		t.Errorf("without CLAUDE.md: %+v", f)
	}
	if f = plan(t, ClaudeMD, "CLAUDE.md", "x"); !strings.Contains(f.Todo, "add this line") {
		t.Errorf("without the import: %+v", f)
	}
	if f = plan(t, ClaudeMD, "CLAUDE.md", "@P.md"); f.Todo != "" {
		t.Errorf("with the import: %+v", f)
	}
	if !f.Current(strings.ReplaceAll(f.Want, "\n", "\r\n")) || f.Current(f.Want+"x") {
		t.Error("CRLF counts as a difference, or a change does not")
	}
}

func TestWarnings(t *testing.T) {
	both := []string{AgentsMD, CursorRules}
	if w := Warnings(both, nil, false); len(w) != 1 || !strings.Contains(w[0], "twice") {
		t.Errorf("both targets: %q", w)
	}
	if w := Warnings(both, nil, true); len(w) != 0 {
		t.Errorf("only outputs: %q", w)
	}
	full := File{Path: "AGENTS.md", Want: strings.Repeat("x", codexLimit)}
	if w := Warnings([]string{AgentsMD}, []File{full}, false); len(w) != 0 {
		t.Errorf("at the limit: %q", w)
	}
	full.Want += "x"
	if w := Warnings([]string{AgentsMD}, []File{full}, false); len(w) != 1 || !strings.Contains(w[0], "32769 bytes") {
		t.Errorf("over the limit: %q", w)
	}
}

func files(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		name, _ := filepath.Rel(root, path)
		if d.IsDir() {
			found[filepath.ToSlash(name)+"/"] = ""
			return nil
		}
		data, err := os.ReadFile(path)
		found[filepath.ToSlash(name)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestWrite(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(root, []File{{Path: "a", Want: "new"}, {Path: "x/y/b", Want: "b"}}); err != nil {
		t.Fatal(err)
	}
	if got := files(t, root); len(got) != 4 || got["a"] != "new" || got["x/y/b"] != "b" {
		t.Errorf("the files are %q", got)
	}
	if info, err := os.Stat(filepath.Join(root, "a")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the mode of a changed: %v, %v", info.Mode(), err)
	}
}

// A directory in the place of a file makes the last step fail, after others were done.
func TestWriteAllOrNothing(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("no")
	rename = func(from, to string) error {
		if filepath.Base(to) == "last" {
			return fail
		}
		return os.Rename(from, to)
	}
	defer func() { rename = os.Rename }()
	for _, last := range []string{"dir", "last"} {
		err := Write(root, []File{{Path: "a", Want: "new"}, {Path: "x/b", Want: "b"}, {Path: last, Want: "c"}})
		if err == nil || last == "last" && !errors.Is(err, fail) {
			t.Errorf("%s: error is %v", last, err)
		}
		if got := files(t, root); len(got) != 2 || got["a"] != "old" {
			t.Errorf("%s: after the error the files are %q", last, got)
		}
	}
}

func TestWriteKeepsLinks(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "CLAUDE.md"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "AGENTS.md")
	if err := os.Symlink("CLAUDE.md", link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	if err := Write(root, []File{{Path: "AGENTS.md", Want: "new"}}); err != nil {
		t.Fatal(err)
	}
	if to, err := os.Readlink(link); err != nil || to != "CLAUDE.md" {
		t.Errorf("the link is gone: %q, %v", to, err)
	}
	if got := files(t, root); got["CLAUDE.md"] != "new" || len(got) != 2 {
		t.Errorf("the files are %q", got)
	}
}
