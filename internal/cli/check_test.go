package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// The two ways to compare with the lock.
const (
	full  = "check"
	short = "check --digests-only"
)

// checks runs both and expects that they change nothing.
func (p *fixture) checks(want int, contains ...string) {
	p.t.Helper()
	for _, command := range []string{full, short} {
		p.check(command, want, contains...)
	}
}

func (p *fixture) check(command string, want int, contains ...string) string {
	p.t.Helper()
	before := p.state()
	out := p.run(want, command, contains...)
	if p.state() != before {
		p.t.Errorf("%s changed something", command)
	}
	return out
}

func (p *fixture) mkdir(name string) {
	p.t.Helper()
	if err := os.MkdirAll(p.path(name), 0o755); err != nil {
		p.t.Fatal(err)
	}
}

func TestCheckRows(t *testing.T) {
	p := newProject(t)
	p.checks(2, "there is no .bahamas.lock yet; run bahamas upgrade")
	p.manifest(`targets = ["agents-md", "claude-md"]`, "")
	p.run(0, "upgrade")
	manifest, lock := p.read(".bahamas.toml"), p.read(".bahamas.lock")
	text, agents := p.read(lighthouse), p.read("AGENTS.md")
	good := func() {
		t.Helper()
		edit(t, p.path(".bahamas.toml"), to(manifest))
		edit(t, p.path(".bahamas.lock"), to(lock))
		edit(t, p.path(lighthouse), to(text))
		edit(t, p.path("AGENTS.md"), to(agents))
		edit(t, p.path("CLAUDE.md"), to("@"+lighthouse+"\n"))
		p.checks(0, lighthouse+" is current", "AGENTS.md is current")
	}
	good()
	if out := p.check(short, 0); !strings.Contains(out, "Only the digests in the lock") {
		t.Errorf("the short form does not say what it leaves out:\n%s", out)
	}

	// A file cannot be read.
	edit(t, p.path(".bahamas.toml"), to("nope"))
	p.checks(2, ".bahamas.toml:1:")
	good()
	edit(t, p.path(".bahamas.lock"), to("<<<<<<< HEAD\n"+lock))
	p.checks(2, "delete it and run bahamas upgrade")
	good()

	// The manifest names another source. That ends the command, whatever else is wrong.
	p.replace(p.path(".bahamas.toml"), `ref = "main"`, `ref = "other"`)
	edit(t, p.path(lighthouse), to("edited"))
	for _, command := range []string{full, short} {
		if out := p.check(command, 1, "[source] in .bahamas.toml is not the one in .bahamas.lock; run bahamas upgrade"); strings.Contains(out, lighthouse) {
			t.Errorf("%s goes on:\n%s", command, out)
		}
	}
	good()

	// Another setting. The rest is compared with the values of the manifest.
	p.manifest(`targets = ["agents-md", "claude-md"]`+"\ntags = [\"website\"]", "")
	p.checks(1, "tags in .bahamas.toml and in .bahamas.lock are not the same", "bahamas sync")
	p.check(full, 1, ".bahamas.lock is not what sync would write")
	p.manifest(`targets = ["agents-md", "claude-md"]`, "\n[params.github]\nrepo = \"example/other\"\n")
	p.checks(1, "params in .bahamas.toml and in .bahamas.lock are not the same", "bahamas sync")
	p.manifest(`targets = ["agents-md", "claude-md", "cursor-rules"]`, "")
	p.checks(1, "targets in .bahamas.toml", ".cursor/rules/lighthouse.mdc does not exist", lighthouse+" is current", "bahamas sync")
	p.check(short, 1, ".cursor/rules/lighthouse.mdc is not in [outputs]")
	p.manifest(`targets = ["claude-md"]`, "")
	p.checks(1, "targets in .bahamas.toml", "remove the part of AGENTS.md", lighthouse+" is current")
	p.check(short, 1, "AGENTS.md is in [outputs] of .bahamas.lock, but no target writes it")
	good()

	// An output was edited or is missing. The versions of bahamas are named.
	p.replace(p.path(lighthouse), "Every change", "No change")
	p.checks(1, lighthouse, "AGENTS.md is current", "This is bahamas ", ".bahamas.lock was written by ", "bahamas sync")
	p.check(full, 1, "-- No change", "+- Every change")
	p.check(short, 1, lighthouse+" does not have the digest in .bahamas.lock")
	good()
	p.replace(p.path("AGENTS.md"), "Every change", "No change")
	p.checks(1, "AGENTS.md", lighthouse+" is current", "bahamas sync")
	p.check(short, 1, "AGENTS.md does not have the digest in .bahamas.lock")
	good()
	if err := os.Remove(p.path(lighthouse)); err != nil {
		t.Fatal(err)
	}
	p.checks(1, lighthouse+" does not exist", "AGENTS.md is current", "bahamas sync")
	good()

	// What is not ours, line ends and a mark at the beginning are no difference.
	edit(t, p.path("AGENTS.md"), to("\ufeff"+strings.ReplaceAll(agents+"Mine", "\n", "\r\n")))
	edit(t, p.path(lighthouse), to(strings.ReplaceAll(text, "\n", "\r\n")))
	p.checks(0)
	good()

	// The import or the markers are missing. An edited output is found as well.
	edit(t, p.path("CLAUDE.md"), to("Nothing\n"))
	edit(t, p.path("AGENTS.md"), to("Nothing\n"))
	p.checks(1, "add this line to CLAUDE.md", "AGENTS.md has no markers", lighthouse+" is current", "To write the files, run:")
	for _, command := range []string{full, short} {
		if out := p.check(command, 1); strings.Contains(out, "This is bahamas") || strings.Contains(out, "AGENTS.md does not") {
			t.Errorf("%s: no output has another content:\n%s", command, out)
		}
	}
	p.replace(p.path(lighthouse), "Every change", "No change")
	p.checks(1, "add this line to CLAUDE.md", "AGENTS.md has no markers", "This is bahamas ")
	good()
	edit(t, p.path("CLAUDE.md"), to("Nothing\n"))
	for _, command := range []string{full, short} {
		if out := p.check(command, 1); strings.Contains(out, "run:") {
			t.Errorf("%s: sync cannot add the import:\n%s", command, out)
		}
	}
	good()

	// [outputs] does not name the outputs.
	p.replace(p.path(".bahamas.lock"), "[outputs]\n", "[outputs]\n\"MORE.md\" = \""+strings.Repeat("0", 64)+"\"\n")
	p.checks(1, "MORE.md", "bahamas sync")
	good()
	_, line, _ := strings.Cut(lock, "[outputs]\n")
	line, _, _ = strings.Cut(line, "\n")
	p.replace(p.path(".bahamas.lock"), line+"\n", "")
	p.checks(1, "AGENTS.md", "bahamas sync")
	p.check(short, 1, "AGENTS.md is not in [outputs]")
	good()

	// Something is left over although the lock is right.
	p.mkdir(".cursor/rules")
	edit(t, p.path(".cursor/rules/lighthouse.mdc"), to("<!-- Compiled by bahamas: x -->\n"))
	for _, command := range []string{full, short} {
		if out := p.check(command, 1, "delete .cursor/rules/lighthouse.mdc", lighthouse+" is current"); strings.Contains(out, "run:") {
			t.Errorf("%s: sync deletes nothing:\n%s", command, out)
		}
	}
}

// What only the full check finds, because the short one believes the lock.
func TestEditedLockIsFound(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	text, lock := p.read(lighthouse), p.read(".bahamas.lock")
	zeros := strings.Repeat("0", 64)
	digest := digestOf(t, p.path(lighthouse))

	p.replace(p.path(".bahamas.lock"), digest, zeros)
	p.checks(1, "bahamas sync")

	// An output and its digest together.
	p.replace(p.path(lighthouse), "Every change", "No change")
	edit(t, p.path(".bahamas.lock"), to(strings.Replace(lock, digest, digestOf(t, p.path(lighthouse)), 1)))
	p.check(short, 0)
	p.check(full, 1, "-- No change", ".bahamas.lock is not what sync would write")
	edit(t, p.path(lighthouse), to(text))

	binding := digestOf(t, filepath.Join(p.source, "bindings/files.toml"))
	edit(t, p.path(".bahamas.lock"), to(strings.Replace(lock, binding, zeros, 1)))
	p.check(short, 0)
	p.check(full, 2, "do not have the digests in .bahamas.lock: binding.")
	edit(t, p.path(".bahamas.lock"), to(strings.Replace(lock, "# Written", "# Edited", 1)))
	p.check(short, 0)
	p.check(full, 1, "-# Edited", "+# Written")

	// Another version of bahamas alone is no difference.
	before := thisVersion
	defer func() { thisVersion = before }()
	thisVersion = func() string { return "v9" }
	edit(t, p.path(".bahamas.lock"), to(lock))
	p.checks(0)
	p.replace(p.path(lighthouse), "Every change", "No change")
	p.checks(1, "This is bahamas v9; .bahamas.lock was written by "+before()+". Another version")
	thisVersion = before
	for _, command := range []string{full, short} {
		if out := p.check(command, 1, "This is bahamas "); strings.Contains(out, "Another version") {
			t.Errorf("%s: it is the same version:\n%s", command, out)
		}
	}
}

func TestCheckNeedsTheSourceOnlyInFull(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	clone := filepath.Join(t.TempDir(), "a clone")
	p.git("clone", "--quiet", p.source, clone)
	p.server.Close()
	if err := os.RemoveAll(filepath.Join(os.Getenv("HOME"), "bahamas")); err != nil {
		t.Fatal(err)
	}
	p.check(full, 2, "use --source DIR", "use --offline", "--digests-only")
	p.check(short, 0)
	if out := p.check(full+" --source "+t.TempDir(), 2, "--digests-only"); strings.Contains(out, "use --source") {
		t.Errorf("--source is there already:\n%s", out)
	}

	code, stdout, stderr := run("check", "--source", clone, "--out", p.root)
	if code != 0 {
		t.Errorf("with a clone: %d\n%s%s", code, stdout, stderr)
	}
	p.replace(p.path(lighthouse), "Every change", "No change")
	code, stdout, stderr = run("check", "--source", clone, "--out", p.root)
	if code != 1 || !strings.Contains(stdout, "bahamas sync --source '"+clone+"' --out ") {
		t.Errorf("the command for sync is not complete: %d\n%s%s", code, stdout, stderr)
	}
	if out := p.check(short, 1); strings.Contains(out, "sync --digests-only") {
		t.Errorf("sync has no --digests-only:\n%s", out)
	}
	p.replace(p.path(lighthouse), "No change", "Every change")

	// Without git.
	t.Setenv("PATH", t.TempDir())
	p.check(short, 0)
	p.check(full, 2, "git")
}

func TestCheckOfASourceThatDoesNotCompile(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	p.manifest(`targets = ["claude-md"]`+"\ntags = [\"nope\"]", "")
	p.check(full, 2, "has no tag nope")
	p.check(short, 1, "tags in .bahamas.toml")
}

// The report of check can end up in a public log, so it shows nothing from outside of the repository
// and nothing from the files of git, which can contain a token.
func TestCheckReadsNothingElse(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	outside := filepath.Join(t.TempDir(), "outside")
	edit(t, outside, to("s3cret\n"))
	p.mkdir(".git")
	edit(t, p.path(".git/config"), to("s3cret\n"))
	files := map[string]string{outside: "leads out of the directory", p.path(".git/config"): "file of git"}
	if info, err := os.Stat("/dev/zero"); err == nil && !info.IsDir() {
		files["/dev/zero"] = "leads out of the directory"
	}
	for _, name := range []string{lighthouse, "CLAUDE.md", ".bahamas.lock", ".bahamas.toml"} {
		text := p.read(name)
		for file, message := range files {
			if err := os.Remove(p.path(name)); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(file, p.path(name)); err != nil {
				t.Skip("no symbolic links here:", err)
			}
			for _, command := range []string{full, short, "sync"} {
				if out := p.run(2, command, name, message); strings.Contains(out, "s3cret") {
					t.Errorf("%s shows the content of %s:\n%s", command, file, out)
				}
			}
		}
		if err := os.Remove(p.path(name)); err != nil {
			t.Fatal(err)
		}
		edit(t, p.path(name), to(text))
	}

	// Where only another target would write, such a link is not our business.
	if err := os.Symlink(filepath.Dir(outside), p.path(".cursor")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("gone", p.path("AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{full, short, "sync"} {
		p.run(0, command)
	}

	if err := os.Remove(p.path(lighthouse)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p.path(lighthouse), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{full, short} {
		p.run(2, command, lighthouse+" is not a regular file")
	}
}

// Somebody compiles a commit that is not merged, and then names the branch main again by hand.
func TestCommitThatIsNotMerged(t *testing.T) {
	p := newProject(t)
	p.git("checkout", "--quiet", "-b", "other")
	p.change("process/process.md", "Every change", "No change")
	commit := p.commit()
	p.replace(p.path(".bahamas.toml"), `ref = "main"`, `ref = "other"`)
	p.run(0, "upgrade")
	p.checks(0)
	for _, name := range []string{".bahamas.toml", ".bahamas.lock"} {
		p.replace(p.path(name), `ref = "other"`, `ref = "main"`)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	p.git("clone", "--quiet", p.source, clone)

	const fetch, sync = "fetch in the clone", "bahamas sync"
	message := []string{`"main" of the source does not contain the commit ` + commit, "run bahamas upgrade", lighthouse + " is current"}
	if out := p.check(full, 1, message...); strings.Contains(out, fetch) || strings.Contains(out, sync) {
		t.Errorf("neither a clone nor sync helps:\n%s", out)
	}
	if out := p.check(full+" --source "+clone, 1, append(message, fetch)...); strings.Contains(out, sync) {
		t.Errorf("sync does not help:\n%s", out)
	}
	p.check(short, 0)
	p.run(0, "sync")
	if out := p.check(full+" --offline", 0, "With --offline it was not tested whether \"main\""); strings.Contains(out, commit) {
		t.Errorf("this was not tested:\n%s", out)
	}

	// The rest is compared too.
	text := p.read(lighthouse)
	edit(t, p.path(lighthouse), to("edited"))
	p.check(full, 1, "does not contain the commit "+commit, "is not what the source compiles to", sync)
	edit(t, p.path(lighthouse), to(text))

	p.git("checkout", "--quiet", "main")
	p.git("merge", "--quiet", "--no-ff", "--message=test", "other")
	p.checks(0)
	if out := p.check(full, 0); strings.Contains(out, "--offline") {
		t.Errorf("it was tested:\n%s", out)
	}
	p.check(full+" --source "+clone, 1, fetch)
	p.git("-C", clone, "fetch", "--quiet")
	p.check(full+" --source "+clone, 0)

	// It cannot be found out.
	shallow := filepath.Join(t.TempDir(), "shallow")
	p.git("clone", "--quiet", "--depth=1", "file:///"+strings.TrimPrefix(filepath.ToSlash(p.source), "/"), shallow)
	p.git("-C", shallow, "fetch", "--quiet", "--depth=1", "origin", commit)
	p.check(full+" --source "+shallow, 2, "has to be a complete clone")
	p.git("branch", "--move", "main", "gone")
	p.check(full, 2, `no tag and no branch "main"`)
	p.git("-C", clone, "fetch", "--quiet", "--prune")
	p.git("-C", clone, "checkout", "--quiet", "--detach")
	for _, branch := range strings.Fields(p.git("-C", clone, "branch", "--format=%(refname:short)", "--list", "main", "other")) {
		p.git("-C", clone, "branch", "--delete", "--force", branch)
	}
	p.check(full+" --source "+clone, 2, `no tag "main"`)
}

func TestOffline(t *testing.T) {
	p := newProject(t)
	var requests atomic.Int32
	handler := p.server.Config.Handler
	p.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		handler.ServeHTTP(w, r)
	})
	p.run(0, "upgrade")
	if requests.Swap(0) == 0 {
		t.Fatal("the requests are not counted")
	}
	state := p.state()
	p.check(full+" --offline", 0, lighthouse+" is current", ".bahamas.lock is current")
	p.replace(p.path(lighthouse), "Every change", "No change")
	p.check(full+" --offline", 1, "bahamas sync --offline --out ")
	p.run(0, "sync --offline", lighthouse+" is written")
	if p.state() != state {
		t.Error("sync --offline writes something else")
	}

	// The commit is not there.
	if err := os.RemoveAll(filepath.Join(os.Getenv("HOME"), "bahamas")); err != nil {
		t.Fatal(err)
	}
	p.stops("sync --offline", "run the command once without --offline")
	if out := p.check(full+" --offline", 2, "run the command once without --offline", "--digests-only"); strings.Contains(out, "use --offline") {
		t.Errorf("--offline is there already:\n%s", out)
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("the server was asked %d times", n)
	}

	// Once without it. Later the server does not answer.
	p.run(0, "sync")
	p.server.Close()
	p.check(full, 2, "git ls-remote", "use --offline", "use --source DIR", "--digests-only")
	p.check(full+" --offline", 0)
	p.run(0, "sync")
}
