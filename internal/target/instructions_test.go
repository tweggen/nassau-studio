package target

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestInstructions(t *testing.T) {
	const link = "link to " // the start of a text that stands for a symbolic link
	for name, c := range map[string]struct {
		files map[string]string
		want  string // the targets
		found int
	}{
		"nothing":                 {nil, "", 0},
		"others only":             {map[string]string{"GEMINI.md": "x", ".github/copilot-instructions.md": "x", ".claude/CLAUDE.md": "x"}, "", 3},
		"Claude":                  {map[string]string{"CLAUDE.md": "x"}, "claude-md", 1},
		"agents":                  {map[string]string{"AGENTS.md": "x"}, "agents-md", 1},
		"both":                    {map[string]string{"CLAUDE.md": "x", "AGENTS.md": "x"}, "agents-md claude-md", 2},
		"Claude imports agents":   {map[string]string{"CLAUDE.md": "@AGENTS.md\n", "AGENTS.md": "x"}, "agents-md", 2},
		"agents import Claude":    {map[string]string{"CLAUDE.md": "x", "AGENTS.md": "@./CLAUDE.md\n"}, "agents-md claude-md", 2},
		"Claude names agents":     {map[string]string{"CLAUDE.md": "See `@AGENTS.md`\n", "AGENTS.md": "x"}, "agents-md claude-md", 2},
		"Claude links to agents":  {map[string]string{"AGENTS.md": "x", "CLAUDE.md": link + "AGENTS.md"}, "agents-md", 2},
		"agents link to Claude":   {map[string]string{"CLAUDE.md": "x", "AGENTS.md": link + "CLAUDE.md"}, "agents-md", 2},
		"Cursor rules":            {map[string]string{".cursor/rules/a.mdc": "x", ".cursor/rules/b/c.mdc": "x"}, "cursor-rules", 1},
		"old Cursor rules":        {map[string]string{".cursorrules": "x"}, "cursor-rules", 1},
		"Cursor beside agents":    {map[string]string{".cursorrules": "x", "AGENTS.md": "x"}, "agents-md", 2},
		"Cursor beside Claude":    {map[string]string{".cursorrules": "x", "CLAUDE.md": "x"}, "claude-md cursor-rules", 2},
		"another file for Cursor": {map[string]string{".cursor/mcp.json": "x"}, "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for file, text := range c.files {
				file = filepath.Join(root, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if to, ok := strings.CutPrefix(text, link); ok {
					if err := os.Symlink(to, file); err != nil {
						t.Skip("no symbolic links here:", err)
					}
				} else if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			found, err := FindInstructions(root)
			if err != nil || len(found) != c.found {
				t.Fatalf("found %v, %v", found, err)
			}
			got, err := Choose(root, found)
			slices.Sort(got)
			if err != nil || strings.Join(got, " ") != c.want {
				t.Errorf("the targets are %v, %v, want %s", got, err, c.want)
			}
		})
	}
}

func TestSizeOfInstructions(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".cursor", "rules", "more"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"CLAUDE.md": "12345", ".cursor/rules/a.mdc": "123", ".cursor/rules/more/b.mdc": "12"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, err := FindInstructions(root)
	want := []Instructions{{Path: "CLAUDE.md", Files: 1, Bytes: 5}, {Path: ".cursor/rules", Dir: true, Files: 2, Bytes: 5}}
	if err != nil || !slices.Equal(found, want) {
		t.Errorf("found %+v, %v", found, err)
	}

	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "private"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "private"), filepath.Join(root, "GEMINI.md")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	if found, err := FindInstructions(root); err == nil || !strings.Contains(err.Error(), "GEMINI.md cannot be read; if it is a symbolic link, remove it") {
		t.Errorf("a link that leads out: %v, %v", found, err)
	}
}
