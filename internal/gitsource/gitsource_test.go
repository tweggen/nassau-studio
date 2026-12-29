package gitsource

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"go.nassau-records.de/bahamas/internal/binding"
	"go.nassau-records.de/bahamas/internal/compile"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/vocab"
	"go.nassau-records.de/bahamas/internal/wiring"
)

// repo is a repository that a test writes to with the user's git.
type repo struct {
	t   *testing.T
	dir string
}

// newRepo returns an empty repository, and keeps the configuration of the machine out of the test.
func newRepo(t *testing.T) repo {
	t.Helper()
	config := filepath.Join(t.TempDir(), "gitconfig")
	write(t, config, "[user]\nname = Test\nemail = test@example.com\n[core]\nautocrlf = false\n[protocol \"file\"]\nallow = always\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := repo{t, t.TempDir()}
	r.git("init", "--quiet", "--initial-branch=main")
	return r
}

func (r repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes a file, commits everything and returns the id of the commit.
func (r repo) commit(name, text string) string {
	r.t.Helper()
	write(r.t, filepath.Join(r.dir, name), text)
	r.git("add", "--all")
	r.git("commit", "--quiet", "--allow-empty", "--message=test")
	return r.git("rev-parse", "HEAD")
}

func (r repo) url() string {
	return "file:///" + strings.TrimPrefix(filepath.ToSlash(r.dir), "/")
}

func (r repo) clone(options ...string) repo {
	r.t.Helper()
	to := repo{r.t, filepath.Join(r.t.TempDir(), "clone")}
	r.git(append(append([]string{"clone", "--quiet"}, options...), r.url(), to.dir)...)
	return to
}

func write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// allowFiles lets a test fetch from a repository on this machine.
func allowFiles(t *testing.T) {
	before := schemes
	schemes = []string{"file"}
	t.Cleanup(func() { schemes = before })
}

func cached(t *testing.T, r repo) *Repo {
	t.Helper()
	c, err := Cached(t.TempDir(), r.url())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func checkout(t *testing.T, r repo) *Repo {
	t.Helper()
	c, err := Checkout(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func latest(t *testing.T, r *Repo, ref string) string {
	t.Helper()
	id, err := r.Latest(ref)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func readFile(t *testing.T, r *Repo, commit, name string) string {
	t.Helper()
	tree, err := r.Tree(commit)
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(tree, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func wantError(t *testing.T, err error, part string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), part) {
		t.Errorf("got error %v, want one with %q", err, part)
	}
}

func TestCompileFromCommit(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	if err := os.CopyFS(r.dir, os.DirFS("../../examples")); err != nil {
		t.Fatal(err)
	}
	id := r.commit("README.md", "")
	write(t, filepath.Join(r.dir, "process/process.md"), "not committed\n")

	v := vocab.Builtin()
	text := func(process, all fs.FS) string {
		p, err := source.Load(process, "process", v)
		if err != nil {
			t.Fatal(err)
		}
		b, err := binding.LoadFS(all, "bindings/files.toml", map[string]string{"github.repo": "a/b"}, v)
		if err != nil {
			t.Fatal(err)
		}
		result, err := compile.Compile(p, b.For("claude-md"), nil)
		if err != nil {
			t.Fatal(err)
		}
		return result.Text
	}
	examples := os.DirFS("../../examples")
	want := text(os.DirFS("../../examples/process"), examples)
	for name, from := range map[string]*Repo{"cache": cached(t, r), "checkout": checkout(t, r)} {
		tree, err := from.Tree(id)
		if err != nil {
			t.Fatal(err)
		}
		process, err := fs.Sub(tree, "process")
		if err != nil {
			t.Fatal(err)
		}
		if text(process, tree) != want {
			t.Errorf("%s: the commit does not compile to the same text as the files", name)
		}
	}
}

func TestLatest(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	first := r.commit("a.md", "1")
	c := cached(t, r)
	if got := latest(t, c, "main"); got != first {
		t.Errorf("main is %s, want %s", got, first)
	}

	// The history is rewritten, and a branch takes the place of a directory of branches.
	r.git("branch", "x/y")
	latest(t, c, "x/y")
	r.git("branch", "--delete", "x/y")
	r.git("branch", "x")
	r.git("commit", "--quiet", "--amend", "--message=again")
	second := r.git("rev-parse", "HEAD")
	if got := latest(t, c, "main"); got != second || got == first {
		t.Errorf("main is %s, want %s", got, second)
	}
	if got := latest(t, c, "x"); got != first {
		t.Errorf("x is %s, want %s", got, first)
	}

	// A tag comes before a branch, and an annotated one stands for its commit.
	r.git("tag", "--annotate", "--message=tag", "x", "main")
	if got := latest(t, c, "x"); got != second {
		t.Errorf("the tag x is %s, want %s", got, second)
	}

	// ls-remote also finds names that only end like the one asked for.
	r.git("update-ref", "refs/other/refs/heads/z", "HEAD")
	for _, ref := range []string{"z", "HEAD", "refs/heads/main"} {
		_, err := c.Latest(ref)
		wantError(t, err, "has no tag and no branch")
	}
	r.git("tag", "file", r.git("rev-parse", "HEAD:a.md"))
	_, err := c.Latest("file")
	wantError(t, err, "is a blob and not a commit")
}

func TestTreeFetchesOnlyWhatIsMissing(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	old := r.commit("a.md", "old")
	r.commit("a.md", "new")
	c := cached(t, r)
	if got := readFile(t, c, old, "a.md"); got != "old" {
		t.Errorf("got %q", got)
	}
	if _, err := c.command.run("rev-parse", "--verify", "refs/bahamas/commits/"+old); err != nil {
		t.Errorf("no ref keeps the commit from being removed: %v", err)
	}
	_, err := c.Tree(strings.Repeat("1", 40))
	wantError(t, err, "does not have the commit")

	if err := os.Rename(r.dir, r.dir+"-gone"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, c, old, "a.md"); got != "old" {
		t.Errorf("without the server: got %q", got)
	}
}

// Protocol version 0 has no way to ask for a commit that no branch and no tag points to.
func TestOldServer(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	old := r.commit("a.md", "old")
	r.commit("a.md", "new")
	r.git("config", "--global", "protocol.version", "0")
	c := cached(t, r)
	if err := c.fetch(old + ":refs/bahamas/test"); err == nil {
		t.Fatal("this server is not an old one")
	}
	if got := readFile(t, c, old, "a.md"); got != "old" {
		t.Errorf("got %q", got)
	}
}

func TestCheckoutIsNotFetched(t *testing.T) {
	r := newRepo(t)
	r.commit("a.md", "1")
	clone := r.clone()
	refs := clone.git("for-each-ref")
	later := r.commit("a.md", "2")
	_, err := checkout(t, clone).Tree(later)
	wantError(t, err, "the checkout does not have the commit")
	if got := clone.git("for-each-ref"); got != refs {
		t.Errorf("the refs of the clone were\n%s\nand are\n%s", refs, got)
	}

	_, err = Checkout(t.TempDir())
	wantError(t, err, "is not a Git repository")
}

func contains(t *testing.T, r *Repo, ref, commit string, want bool) {
	t.Helper()
	if got, err := r.Contains(ref, commit); err != nil || got != want {
		t.Errorf("%s contains %.8s: got %t (%v), want %t", ref, commit, got, err, want)
	}
}

func TestContains(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	first := r.commit("a.md", "1")
	r.git("tag", "--annotate", "--message=tag", "v1")
	r.git("branch", "release/1")
	r.git("checkout", "--quiet", "-b", "other")
	unmerged := r.commit("b.md", "other")
	r.git("checkout", "--quiet", "--orphan", "unrelated")
	unrelated := r.commit("c.md", "unrelated")
	r.git("checkout", "--quiet", "main")
	last := r.commit("a.md", "2")

	repos := map[string]*Repo{"cache": cached(t, r)}
	for name, option := range map[string]string{"clone": "--quiet", "bare": "--bare", "mirror": "--mirror", "partial": "--filter=blob:none"} {
		repos[name] = checkout(t, r.clone(option))
	}
	for name, c := range repos {
		t.Log(name)
		for _, id := range []string{first, unmerged, unrelated, last} {
			if _, err := c.Tree(id); err != nil {
				t.Fatal(err)
			}
		}
		contains(t, c, "main", first, true)
		contains(t, c, "main", last, true)
		contains(t, c, "main", unmerged, false)
		contains(t, c, "main", unrelated, false)
		contains(t, c, "other", unmerged, true)
		contains(t, c, "v1", first, true)
		contains(t, c, "v1", last, false)
		contains(t, c, "release/1", first, true)
		for _, ref := range []string{"gone", "release", "refs/heads/main"} { // release is only a part of a name
			_, err := c.Contains(ref, first)
			wantError(t, err, "no tag")
		}
		_, err := c.Contains("main^{tree}", first)
		wantError(t, err, "the ref")
		_, err = c.Contains("main", strings.Repeat("1", 40)) // no answer is not a no
		wantError(t, err, "git merge-base")
		_, err = c.Contains("main", "--all")
		wantError(t, err, "has to be a complete commit id")
	}

	// The server is asked where the branch is now, also if its history was rewritten.
	c := repos["cache"]
	later := r.commit("a.md", "3")
	if _, err := c.Tree(later); err != nil {
		t.Fatal(err)
	}
	contains(t, c, "main", later, true)
	r.git("reset", "--quiet", "--hard", last)
	contains(t, c, "main", later, false)
}

// What counts as a branch of the source in a clone.
func TestContainsInAClone(t *testing.T) {
	r := newRepo(t)
	first := r.commit("a.md", "1")
	r.git("branch", "other")
	last := r.commit("a.md", "2")
	r.git("checkout", "--quiet", "other")
	unmerged := r.commit("b.md", "other")

	// The local branch has a merge that nobody has pushed, or is behind.
	clone := r.clone("--branch=main")
	clone.git("merge", "--quiet", "--message=test", "origin/other")
	contains(t, checkout(t, clone), "main", unmerged, false)
	clone.git("reset", "--quiet", "--hard", first)
	contains(t, checkout(t, clone), "main", last, true)

	// A damaged branch of origin does not make the local one count.
	clone.git("merge", "--quiet", "--message=test", "origin/other")
	clone.git("pack-refs", "--all")
	for _, damaged := range []string{"garbage\n", ""} {
		write(t, filepath.Join(clone.dir, ".git/refs/remotes/origin/main"), damaged)
		_, err := checkout(t, clone).Contains("main", unmerged)
		wantError(t, err, "broken ref refs/remotes/origin/main")
	}

	// Without origin, the local branch is all there is.
	clone = r.clone("--branch=main", "--origin=upstream")
	contains(t, checkout(t, clone), "main", last, true)
	contains(t, checkout(t, clone), "main", unmerged, false)

	_, err := checkout(t, r.clone("--branch=other", "--single-branch")).Contains("main", first)
	wantError(t, err, "fetch it there")

	// The full name of a tag is not the name of a branch.
	r.git("branch", "refs/tags/main", unmerged)
	contains(t, checkout(t, r.clone("--mirror")), "main", unmerged, false)
	r.git("branch", "--delete", "--force", "refs/tags/main")

	// A tag comes before a branch, as in Latest.
	r.git("tag", "main", unmerged)
	contains(t, checkout(t, r.clone()), "main", unmerged, true)
	contains(t, checkout(t, r.clone()), "main", last, false)
}

// Where the history is missing, git says that a commit is not in it.
func TestContainsInAShallowClone(t *testing.T) {
	r := newRepo(t)
	first := r.commit("a.md", "1")
	r.commit("a.md", "2")
	last := r.commit("a.md", "3")
	clone := r.clone("--depth=1")
	clone.git("fetch", "--quiet", "--depth=1", "origin", first)
	c := checkout(t, clone)
	contains(t, c, "main", last, true)
	_, err := c.Contains("main", first)
	wantError(t, err, "has to be a complete clone")
}

func TestOffline(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	old := r.commit("a.md", "old")
	online := cached(t, r)
	c := online.Offline()
	_, err := c.Tree(old)
	wantError(t, err, "run the command once without --offline")
	if got := readFile(t, online, old, "a.md"); got != "old" {
		t.Errorf("got %q", got)
	}
	if got := readFile(t, c, old, "a.md"); got != "old" {
		t.Errorf("offline: got %q", got)
	}
	_, err = c.Tree(r.commit("a.md", "new"))
	wantError(t, err, "run the command once without --offline")
}

// Settings that change the files of a checkout change nothing here.
func TestSameBytes(t *testing.T) {
	r := newRepo(t)
	write(t, filepath.Join(r.dir, ".gitattributes"), "a.md text eol=crlf ident\nb.md -text filter=other\n")
	r.commit("a.md", "one\ntwo $Id$\n")
	id := r.commit("b.md", "one\n")
	clone := r.clone("--config=core.autocrlf=true", "--config=filter.other.smudge=sed s/one/three/")
	for name, change := range map[string]string{"a.md": "one\r\ntwo $Id: ", "b.md": "three\n"} {
		if data, err := os.ReadFile(filepath.Join(clone.dir, name)); err != nil || !strings.HasPrefix(string(data), change) {
			t.Fatalf("the settings have no effect on %s in the checkout: %q, %v", name, data, err)
		}
		write(t, filepath.Join(clone.dir, name), "not committed\n")
		clone.git("add", name)
	}
	for name, want := range map[string]string{"a.md": "one\ntwo $Id$\n", "b.md": "one\n"} {
		if got := readFile(t, checkout(t, clone), id, name); got != want {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// A clone can show other content under the id of a commit.
func TestReplacedCommit(t *testing.T) {
	r := newRepo(t)
	good := r.commit("a.md", "good")
	bad := r.commit("a.md", "bad")
	r.git("replace", good, bad)
	if got := r.git("show", good+":a.md"); got != "bad" {
		t.Fatalf("git shows %q", got)
	}
	if got := readFile(t, checkout(t, r), good, "a.md"); got != "good" {
		t.Errorf("got %q", got)
	}
}

// In a partial clone, git fetches a missing file when it is read, with a program that the
// configuration names. Each of the two limits has to be enough alone: an older git knows only one.
func TestNoCommandOfTheCloneRuns(t *testing.T) {
	r := newRepo(t)
	r.git("config", "uploadpack.allowFilter", "true")
	id := r.commit("a.md", "text")
	blob := r.git("rev-parse", "HEAD:a.md")
	ran := filepath.ToSlash(filepath.Join(t.TempDir(), "ran"))
	touch := "echo >'" + ran + "'"
	before := noLazyFetch
	t.Cleanup(func() { noLazyFetch = before })
	for name, config := range map[string][]string{
		"file": {"remote.origin.uploadpack", touch + "; git-upload-pack"},
		"ssh":  {"remote.origin.url", "ssh://example.invalid/a", "core.sshCommand", touch + "; false", "ssh.variant", "ssh"},
	} {
		clone := r.clone("--filter=blob:none", "--no-checkout")
		config = append(config, "core.fsmonitor", touch, "core.pager", touch+"; cat", "diff.external", touch, "alias.cat-file", "!"+touch)
		for i := 0; i < len(config); i += 2 {
			clone.git("config", config[i], config[i+1])
		}
		for _, noLazyFetch = range []string{"0", "1"} {
			tree, err := checkout(t, clone).Tree(id)
			if err != nil {
				t.Fatal(err)
			}
			_, err = tree.ReadFile("a.md")
			wantError(t, err, "has to be a complete clone")
			contains(t, checkout(t, clone), "main", id, true)
			_, err = checkout(t, clone).Contains("main", strings.Repeat("1", 40)) // git would fetch this too
			wantError(t, err, "git merge-base")
			if _, err := os.Stat(ran); err == nil {
				t.Errorf("%s, GIT_NO_LAZY_FETCH=%s: a command from the configuration of the clone ran", name, noLazyFetch)
				os.Remove(ran)
			}
		}
		_ = exec.Command("git", "-C", clone.dir, "cat-file", "blob", blob).Run()
		if err := os.Remove(ran); err != nil {
			t.Errorf("%s: the command does not run without the limits either, so this test shows nothing", name)
		}
	}
}

// Runs at the same time share a cache.
func TestParallelRuns(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	want := map[string]string{}
	for _, ref := range []string{"one", "two", "three"} {
		want[ref] = r.commit("a.md", ref)
		r.git("branch", ref)
	}
	for range 3 {
		cache := t.TempDir()
		var wg sync.WaitGroup
		for range 3 {
			for ref, id := range want {
				wg.Go(func() {
					c, err := Cached(cache, r.url())
					if err != nil {
						t.Error(err)
						return
					}
					if got, err := c.Latest(ref); err != nil || got != id {
						t.Errorf("%s is %s, want %s; error %v", ref, got, id, err)
						return
					}
					tree, err := c.Tree(id)
					if err != nil {
						t.Error(err)
						return
					}
					if data, err := tree.ReadFile("a.md"); err != nil || string(data) != ref {
						t.Errorf("%s: got %q, %v", ref, data, err)
					}
				})
			}
		}
		wg.Wait()
		if entries, err := os.ReadDir(cache); err != nil || len(entries) != 1 {
			t.Errorf("the cache contains %v, %v", entries, err)
		}
	}
}

// Objects arrive one by one. While another run fetches, or after one was stopped, the cache can have a
// commit without its directory or without its files.
func TestIncompleteCommit(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	id := r.commit("dir/a.md", "text")
	for _, arrived := range [][]string{{id}, {id, id + "^{tree}"}, {id, id + "^{tree}", id + ":dir"}} {
		c := cached(t, r)
		for _, object := range arrived {
			kind := r.git("cat-file", "-t", object)
			content, err := exec.Command("git", "-C", r.dir, "cat-file", kind, object).Output()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.command.runWith(string(content), "hash-object", "-w", "-t", kind, "--stdin"); err != nil {
				t.Fatal(err)
			}
		}
		tree, err := c.Tree(id)
		if err != nil {
			t.Errorf("with %d objects: %v", len(arrived), err)
			continue
		}
		if data, err := tree.ReadFile("dir/a.md"); err != nil || string(data) != "text" {
			t.Errorf("with %d objects: got %q, %v", len(arrived), data, err)
		}
	}
}

func TestDamagedCache(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	id := r.commit("a.md", "text")
	c := cached(t, r)
	if _, err := c.Tree(id); err != nil {
		t.Fatal(err)
	}
	blob := r.git("rev-parse", id+":a.md")
	object := filepath.Join(c.dir, "objects", blob[:2], blob[2:])
	os.Chmod(object, 0o600) // or Windows does not delete it
	if err := os.Remove(object); err != nil {
		t.Fatal(err)
	}
	_, err := c.Tree(id)
	wantError(t, err, "the cache is damaged")
	wantError(t, err, filepath.ToSlash(c.dir))
	if err := os.RemoveAll(c.dir); err != nil {
		t.Fatal(err)
	}
	c, err = Cached(filepath.Dir(c.dir), r.url())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Tree(id); err != nil {
		t.Errorf("after deleting it, as the message says: %v", err)
	}
}

// Another run holds the locks of the refs: the commit arrives, but every fetch fails.
func TestLockedRef(t *testing.T) {
	r := newRepo(t)
	allowFiles(t)
	id := r.commit("a.md", "text")
	c := cached(t, r)
	dir, err := c.command.run("rev-parse", "--absolute-git-dir")
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"commits/" + id, "all/heads/main"} {
		write(t, filepath.Join(strings.TrimSpace(string(dir)), "refs/bahamas", ref+".lock"), "")
	}
	if got := readFile(t, c, id, "a.md"); got != "text" {
		t.Errorf("got %q", got)
	}
}

// lsTree returns the files of a commit.
func lsTree(t *testing.T, r repo, id string) *Tree {
	t.Helper()
	tree, err := checkout(t, r).Tree(id)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func TestDirectories(t *testing.T) {
	r := newRepo(t)
	r.commit("dir/sub/a.md", "text")
	r.commit("dir.md", "")
	r.commit("dir/b", "")
	r.git("update-index", "--chmod=+x", "dir/b")
	blob := r.git("rev-parse", "HEAD:dir/sub/a.md")
	r.git("update-index", "--add", "--cacheinfo", "120000,"+blob+",dir/link")
	r.git("update-index", "--add", "--cacheinfo", "160000,"+r.git("rev-parse", "HEAD")+",dir/module")
	r.git("commit", "--quiet", "--message=test")
	tree := lsTree(t, r, r.git("rev-parse", "HEAD"))
	below, err := fs.Sub(tree, "dir")
	if err != nil {
		t.Fatal(err)
	}
	tree.command = command{global: []string{"--no-such-option"}} // from here on, git cannot be asked

	modes := map[string]fs.FileMode{
		".": fs.ModeDir | 0o755, "dir": fs.ModeDir | 0o755, "dir.md": 0o644, "dir/b": 0o755,
		"dir/link": fs.ModeSymlink | 0o777, "dir/module": fs.ModeIrregular, "dir/sub": fs.ModeDir | 0o755, "dir/sub/a.md": 0o644,
	}
	list := func(fsys fs.FS, name string) (names []string) {
		t.Helper()
		entries, err := fs.ReadDir(fsys, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			names = append(names, e.Name())
			full := e.Name()
			if fsys == below {
				full = "dir/" + full
			}
			if info, err := e.Info(); err != nil || info.Mode() != modes[full] || e.Type() != modes[full].Type() {
				t.Errorf("%s in a list is %v, %v; want %v", full, e, err, modes[full])
			}
		}
		return names
	}
	if got := list(tree, "."); !slices.Equal(got, []string{"dir", "dir.md"}) {
		t.Errorf("the top has %q", got)
	}
	if got := list(below, "."); !slices.Equal(got, []string{"b", "link", "module", "sub"}) {
		t.Errorf("dir has %q", got)
	}

	for name, mode := range modes {
		if info, err := fs.Lstat(tree, name); err != nil || info.Mode() != mode || info.IsDir() != mode.IsDir() {
			t.Errorf("Lstat of %s: %v, %v; want %v", name, info, err, mode)
		}
		if info, err := fs.Stat(tree, name); name != "dir/link" && (err != nil || info.Mode() != mode) {
			t.Errorf("Stat of %s: %v, %v; want %v", name, info, err, mode)
		}
	}
	if info, err := fs.Stat(below, "."); err != nil || !info.IsDir() || info.Name() != "dir" {
		t.Errorf("Stat below Sub: %v, %v", info, err)
	}
	_, err = tree.Stat("dir/link")
	wantError(t, err, "dir/link is a symbolic link")
	_, err = tree.Open("dir.md")
	wantError(t, err, "unsupported")

	for name, want := range map[string]string{
		"dir/link/x":   "dir/link is a symbolic link",
		"dir/module/x": "dir/module is a submodule",
		"dir/none":     "not exist",
		"../dir":       "has to be a path inside",
	} {
		_, err := tree.Lstat(name)
		wantError(t, err, want)
		_, err = tree.ReadDir(name)
		wantError(t, err, want)
	}
	for name, want := range map[string]string{"dir.md": "is not a directory", "dir/link": "is a symbolic link", "dir/module": "is a submodule"} {
		_, err := tree.ReadDir(name)
		wantError(t, err, want)
	}
}

// git mktree makes a tree with such names, and git ls-tree shows them.
func TestImpossibleNames(t *testing.T) {
	for _, name := range []string{".", ".."} {
		tree := &Tree{entries: map[string]entry{".": {mode: modeDirectory}, "a": {mode: modeDirectory}}, names: map[string][]string{".": {"a"}, "a": {name}}}
		err := fs.WalkDir(tree, ".", func(_ string, _ fs.DirEntry, err error) error { return err })
		wantError(t, err, "which no file can have")
	}
}

// A package is the same in a commit and in a checkout.
func TestPackageFromCommit(t *testing.T) {
	r := newRepo(t)
	if err := os.CopyFS(filepath.Join(r.dir, "adapters"), os.DirFS("../../examples/adapters")); err != nil {
		t.Fatal(err)
	}
	id := r.commit("adapters/files/claude-code/package.sig", "signature\n")
	load := func(top fs.FS) ([]*wiring.Package, error) {
		dir, err := fs.Sub(top, "adapters/files")
		if err != nil {
			t.Fatal(err)
		}
		return wiring.Load(dir, "adapters/files", "files")
	}
	want, err := load(os.DirFS(r.dir))
	if err != nil || len(want) != 1 {
		t.Fatalf("the checkout has %d packages, %v", len(want), err)
	}
	if got, err := load(lsTree(t, r, id)); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("the commit has\n%+v, %v\nand the checkout\n%+v", got, err, want)
	}

	blob := r.git("rev-parse", "HEAD:adapters/files/adapter.toml")
	r.git("update-index", "--add", "--cacheinfo", "120000,"+blob+",adapters/files/claude-code/hooks/link.sh")
	r.git("commit", "--quiet", "--message=test")
	_, err = load(lsTree(t, r, r.git("rev-parse", "HEAD")))
	wantError(t, err, "adapters/files/claude-code/hooks/link.sh: is a symbolic link")
}

func TestReadFile(t *testing.T) {
	r := newRepo(t)
	r.commit("dir/a.md", "text")
	r.commit("ü b.md", "name")
	blob := r.git("rev-parse", "HEAD:dir/a.md")
	r.git("update-index", "--add", "--cacheinfo", "120000,"+blob+",link")
	r.git("update-index", "--add", "--cacheinfo", "160000,"+r.git("rev-parse", "HEAD")+",sub")
	r.git("commit", "--quiet", "--message=test")
	c := checkout(t, r)
	id := r.git("rev-parse", "HEAD")
	if got := readFile(t, c, id, "ü b.md"); got != "name" {
		t.Errorf("got %q", got)
	}
	tree, err := c.Tree(id)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"link":        "link is a symbolic link",
		"link/a.md":   "link is a symbolic link",
		"sub":         "sub is a submodule",
		"sub/a.md":    "sub is a submodule",
		"dir":         "is a directory",
		".":           "is a directory",
		"no.md":       "does not exist",
		"DIR/a.md":    "does not exist",
		"../a.md":     "inside the source repository",
		"/dir/a.md":   "inside the source repository",
		"dir/../a.md": "inside the source repository",
		`dir\a.md`:    "inside the source repository",
		"-a.md":       "starts with -",
	} {
		_, err := tree.ReadFile(name)
		wantError(t, err, want)
	}

	// The paths are those of the repository, also if the directory is not its top.
	below, err := Checkout(filepath.Join(r.dir, "dir"))
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, below, id, "dir/a.md"); got != "text" {
		t.Errorf("got %q", got)
	}

	// The same limits hold for the adapters of a binding.
	for ref, want := range map[string]string{
		"../../adapter": "outside of the source",
		"../link":       "link is a symbolic link",
		"../sub":        "sub is a submodule",
	} {
		text := "format = 0\nname = \"b\"\n[adapters]\na = \"" + ref + "\"\n"
		id := r.commitIndexed("bindings/b.toml", text)
		tree, err := c.Tree(id)
		if err != nil {
			t.Fatal(err)
		}
		_, err = binding.LoadFS(tree, "bindings/b.toml", nil, vocab.Builtin())
		wantError(t, err, want)
	}
}

// commitIndexed commits a file without looking at the others on disk.
func (r repo) commitIndexed(name, text string) string {
	r.t.Helper()
	write(r.t, filepath.Join(r.dir, name), text)
	r.git("add", name)
	r.git("commit", "--quiet", "--message=test")
	return r.git("rev-parse", "HEAD")
}

func TestCheckURL(t *testing.T) {
	for _, s := range []string{"https://example.com/a.git", "https://example.com:8443/a", "ssh://git@example.com/a.git", "ssh://example.com/~me/a"} {
		if err := CheckURL(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	const secret = "s3cret"
	for s, want := range map[string]string{
		"":                                    "has to start with https:// or ssh://",
		"git@example.com:a/" + secret:         "has to start with",
		"../" + secret:                        "has to start with",
		"-u" + secret:                         "has to start with",
		"http://example.com/" + secret:        "has to start with",
		"git://example.com/" + secret:         "has to start with",
		"file:///" + secret:                   "has to start with",
		"ext::sh -c " + secret:                "has to start with",
		"ext::https://" + secret:              "has to start with",
		"HTTPS://" + secret:                   "has to start with",
		"https://" + secret + "@example.com/": "contains a user name, a password or a token",
		"https://a:" + secret + "@b/":         "contains a user name, a password or a token",
		"ssh://a:" + secret + "@b/":           "contains a password",
		"https://b/a?token=" + secret:         "cannot have a part",
		"https://b/a?":                        "cannot have a part",
		"https://b/a#" + secret:               "cannot have a part",
		"https://b/a\n" + secret:              "is not a valid URL",
		"https://b/%zz" + secret:              "is not a valid URL",
		"ssh://-o" + secret + "/a":            "starts with -",
		"ssh://-o" + secret + "@b/a":          "starts with -",
		"ssh://%2Do" + secret + "@b/a":        "starts with -",
	} {
		err := CheckURL(s)
		wantError(t, err, want)
		if err != nil && strings.Contains(err.Error(), secret) {
			t.Errorf("the error for %q repeats it: %v", s, err)
		}
		if _, err := Cached(t.TempDir(), s); err == nil {
			t.Errorf("Cached accepts %q", s)
		}
	}
}

func TestCheckRefAndCommit(t *testing.T) {
	for _, s := range []string{"main", "v1.0", "feature/x"} {
		if err := CheckRef(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	c := &Repo{url: "https://example.invalid/"}
	for _, s := range []string{"", "-x", "--upload-pack=x", "a..b", "main:x", "main^{tree}", "main~1", "a b", "*", "a\nb", "@{1}"} {
		if CheckRef(s) == nil {
			t.Errorf("the ref %q is accepted", s)
		}
		_, err := c.Latest(s)
		wantError(t, err, "the ref")
	}

	r := newRepo(t)
	id := r.commit("a.md", "text")
	r.git("tag", "--annotate", "--message=tag", "v1")
	here := checkout(t, r)
	for _, s := range []string{"", "main", "HEAD", id[:12], id + "^{tree}", id + "\n", strings.ToUpper(id), "-" + id[1:], id + ":a.md"} {
		_, err := here.Tree(s)
		wantError(t, err, "has to be a complete commit id")
	}
	for name, want := range map[string]string{"HEAD^{tree}": "is a tree", "HEAD:a.md": "is a blob", "v1": "is a tag"} {
		_, err := here.Tree(r.git("rev-parse", name))
		wantError(t, err, want)
	}
}

// The user's configuration can turn an allowed URL into another one.
func TestOnlyTheAllowedProtocols(t *testing.T) {
	r := newRepo(t)
	r.commit("a.md", "text")
	ran := filepath.ToSlash(filepath.Join(t.TempDir(), "ran"))
	for _, other := range []string{r.url(), "ext::sh -c touch% " + ran + "% #", "http://127.0.0.1:1/"} {
		r.git("config", "--global", "--replace-all", "url."+other+".insteadOf", "https://example.invalid/")
		c, err := Cached(t.TempDir(), "https://example.invalid/")
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Latest("main")
		wantError(t, err, "not allowed")
		_, err = c.Tree(strings.Repeat("1", 40))
		wantError(t, err, "not allowed")
		r.git("config", "--global", "--unset-all", "url."+other+".insteadOf")
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a command from a URL ran")
	}
}

func TestServer(t *testing.T) {
	newRepo(t)
	t.Setenv("GIT_SSL_NO_VERIFY", "1")
	var reached atomic.Bool
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer plain.Close()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/moved") {
			http.Redirect(w, req, plain.URL+req.URL.String(), http.StatusFound)
			return
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	c, err := Cached(t.TempDir(), server.URL+"/moved")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Latest("main"); err == nil || reached.Load() {
		t.Errorf("a redirect to http was followed; error %v", err)
	}
	if c, err = Cached(t.TempDir(), server.URL+"/private"); err != nil {
		t.Fatal(err)
	}
	_, err = c.Latest("main")
	wantError(t, err, "terminal prompts disabled")
}

// bahamas may run in a hook, where git sets variables for the repository of the hook.
func TestEnvironment(t *testing.T) {
	r := newRepo(t)
	id := r.commit("a.md", "text")
	other := repo{t, t.TempDir()}
	other.git("init", "--quiet")
	c := checkout(t, r)
	t.Setenv("GIT_DIR", filepath.Join(other.dir, ".git"))
	t.Setenv("GIT_OBJECT_DIRECTORY", filepath.Join(other.dir, ".git", "objects"))
	if got := readFile(t, c, id, "a.md"); got != "text" {
		t.Errorf("got %q", got)
	}

	from := []string{"PATH=x", "GIT_DIR=x", "GIT_CONFIG_PARAMETERS=x", "GIT_ALLOW_PROTOCOL=ext", "GIT_SSH_COMMAND=ssh", "GIT_CONFIG_KEY_0=x", "GIT_TERMINAL_PROMPT=0"}
	got := strings.Join(environment(from, []string{"https", "ssh"}, true), " ")
	want := "PATH=x GIT_SSH_COMMAND=ssh GIT_CONFIG_KEY_0=x GIT_TERMINAL_PROMPT=0 LC_ALL=C GIT_ALLOW_PROTOCOL=https:ssh GIT_NO_LAZY_FETCH=1 GIT_NO_REPLACE_OBJECTS=1"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if runtime.GOOS == "windows" && strings.Contains(strings.Join(environment([]string{"git_dir=x"}, nil, true), " "), "git_dir") {
		t.Error("git_dir is passed on, and Windows does not distinguish it from GIT_DIR")
	}
}

func TestErrors(t *testing.T) {
	if got := withoutCredentials("fatal: https://user:token@example.com/a@b: no"); got != "fatal: https://***@example.com/a@b: no" {
		t.Errorf("got %q", got)
	}
	const url = "https://user:token@example.com/"
	allowFiles(t)
	c := cached(t, newRepo(t))
	_, err := c.command.run("ls-tree", url)
	wantError(t, err, "https://***@example.com/")

	// A URL that git could take for an option. CheckURL refuses it, and git must not see one either.
	c.url = "--upload-pack=x"
	_, err = c.Latest("main")
	wantError(t, err, "'--upload-pack=x'")
	wantError(t, c.fetch("main"), "'--upload-pack=x'")

	t.Setenv("PATH", t.TempDir())
	_, err = Checkout(".")
	wantError(t, err, errNoGit.Error())
	wantError(t, CheckRef("main"), errNoGit.Error())
}
