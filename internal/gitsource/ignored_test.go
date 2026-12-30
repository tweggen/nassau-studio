package gitsource

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestIgnored(t *testing.T) {
	r := newRepo(t)
	r.commit(".gitignore", "/a b/\n*.log\n!keep.log\n")
	write(t, filepath.Join(r.dir, "known.log"), "")
	r.git("add", "--force", "known.log")
	other := newRepo(t)
	t.Setenv("GIT_DIR", filepath.Join(other.dir, ".git")) // as in a hook of git
	ignored := func(dir string, want ...string) {
		t.Helper()
		got, err := Ignored(dir, []string{"a b/c/ü", "x.log", "d/x.log", "keep.log", "known.log", ".claude/settings.json"})
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("got %q, %v, want %q", got, err, want)
		}
	}
	ignored(r.dir, "a b/c/ü", "x.log", "d/x.log")
	ignored(other.dir)

	// Not the root of a repository.
	ignored(t.TempDir())
	if err := os.Mkdir(filepath.Join(r.dir, "a b"), 0o755); err != nil {
		t.Fatal(err)
	}
	ignored(filepath.Join(r.dir, "a b"))

	write(t, filepath.Join(r.dir, ".git", "index"), "damaged")
	_, err := Ignored(r.dir, []string{"a"})
	wantError(t, err, "git check-ignore")
}

// The configuration of the repository can name a program that git runs when it looks at the files.
func TestIgnoredRunsNoCommand(t *testing.T) {
	r := newRepo(t)
	r.commit("a", "")
	ran := filepath.ToSlash(filepath.Join(t.TempDir(), "ran"))
	r.git("config", "core.fsmonitor", "echo >'"+ran+"'")
	if _, err := Ignored(r.dir, []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("the program ran")
	}
	_ = exec.Command("git", "-C", r.dir, "status").Run()
	if _, err := os.Stat(ran); err != nil {
		t.Error("the program does not run with git status either, so this test shows nothing")
	}
}
