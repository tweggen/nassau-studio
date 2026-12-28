package cli

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const lighthouse = "LIGHTHOUSE-PROCESS.md"

// fixture is a repository with a manifest, and the source that it names on a server with https.
type fixture struct {
	t      *testing.T
	source string // the repository of the source
	root   string // the repository with the manifest, where bahamas runs
	server *httptest.Server
}

func newProject(t *testing.T) *fixture {
	t.Helper()
	p := newSource(t, examples)
	p.manifest(`targets = ["claude-md"]`, "")
	edit(t, p.path("CLAUDE.md"), to("@"+lighthouse+"\n"))
	return p
}

// newSource puts the files of a directory into the source. The repository that uses it is empty.
func newSource(t *testing.T, files string) *fixture {
	t.Helper()
	home := t.TempDir()
	config := filepath.Join(home, "gitconfig")
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": config, "GIT_CONFIG_NOSYSTEM": "1", "GIT_SSL_NO_VERIFY": "1",
		"HOME": home, "XDG_CACHE_HOME": home, "LocalAppData": home, // for the cache
	} {
		t.Setenv(name, value)
	}
	edit(t, config, to("[user]\nname = Test\nemail = test@example.com\n[core]\nautocrlf = false\n"))
	p := &fixture{t: t, source: filepath.Join(t.TempDir(), "source"), root: t.TempDir()}
	if err := os.CopyFS(p.source, os.DirFS(files)); err != nil {
		t.Fatal(err)
	}
	p.git("init", "--quiet", "--initial-branch=main")
	p.commit()

	backend := filepath.Join(p.git("--exec-path"), "git-http-backend")
	if runtime.GOOS == "windows" {
		backend += ".exe"
	}
	p.server = httptest.NewTLSServer(&cgi.Handler{Path: backend, Env: []string{
		"GIT_PROJECT_ROOT=" + filepath.ToSlash(filepath.Dir(p.source)), "GIT_HTTP_EXPORT_ALL=1",
	}, InheritEnv: []string{"PATH", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM"}, Stderr: io.Discard})
	t.Cleanup(p.server.Close)
	return p
}

func (p *fixture) path(name string) string { return filepath.Join(p.root, name) }

func (p *fixture) git(args ...string) string {
	p.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", p.source}, args...)...).CombinedOutput()
	if err != nil {
		p.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit commits all of the source and returns the id.
func (p *fixture) commit() string {
	p.t.Helper()
	p.git("add", "--all")
	p.git("commit", "--quiet", "--allow-empty", "--message=test")
	return p.git("rev-parse", "HEAD")
}

// change replaces a text in a file of the source, without a commit.
func (p *fixture) change(name, old, new string) {
	p.t.Helper()
	p.replace(filepath.Join(p.source, name), old, new)
}

func (p *fixture) replace(name, old, new string) {
	p.t.Helper()
	edit(p.t, name, func(s string) string {
		if !strings.Contains(s, old) {
			p.t.Fatalf("%s does not contain %q:\n%s", name, old, s)
		}
		return strings.Replace(s, old, new, 1)
	})
}

// manifest writes a manifest. settings come before the table of the source, more after it.
func (p *fixture) manifest(settings, more string) {
	p.t.Helper()
	edit(p.t, p.path(".bahamas.toml"), to("format = 0\n"+settings+`

[source]
git = "`+p.server.URL+`/source"
ref = "main"
process = "process"
binding = "bindings/files.toml"
`+more))
}

func (p *fixture) read(name string) string {
	p.t.Helper()
	data, err := os.ReadFile(p.path(name))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

// run runs a command in the repository. stream is all that it prints.
func (p *fixture) run(want int, command string, contains ...string) (stream string) {
	p.t.Helper()
	code, stdout, stderr := run(append(strings.Fields(command), "--out", p.root)...)
	stream = stdout + stderr
	if code != want {
		p.t.Fatalf("%s: exit code %d, want %d\n%s", command, code, want, stream)
	}
	for _, s := range contains {
		if !strings.Contains(stream, s) {
			p.t.Errorf("%s does not say %q:\n%s", command, s, stream)
		}
	}
	return stream
}

// state is the content of all files in the repository.
func (p *fixture) state() string {
	p.t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(p.root, func(name string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			data, err := os.ReadFile(name)
			b.WriteString("== " + name + "\n" + string(data))
			return err
		}
		return err
	})
	if err != nil {
		p.t.Fatal(err)
	}
	return b.String()
}

// stops expects an error that changes nothing.
func (p *fixture) stops(command string, contains ...string) {
	p.t.Helper()
	before := p.state()
	p.run(2, command, append(contains, "nothing was written")...)
	if p.state() != before {
		p.t.Errorf("%s changed something", command)
	}
}

func TestUpgradeAndSync(t *testing.T) {
	p := newProject(t)
	first := p.git("rev-parse", "HEAD")
	p.stops("sync", "there is no .bahamas.lock yet; run bahamas upgrade")
	p.run(0, "upgrade", "The first version here is lighthouse ", "(commit "+first[:12]+")", lighthouse+" is written.\n.bahamas.lock is written.\n")
	lock := p.read(".bahamas.lock")
	for _, s := range []string{`commit = "` + first + `"`, `files = "`, `github = "builtin"`, `"` + lighthouse + `" = "`} {
		if !strings.Contains(lock, s) {
			t.Errorf("the lock has no %s:\n%s", s, lock)
		}
	}
	state := p.state()
	p.run(0, "upgrade", "is the newest", ".bahamas.lock is current")
	p.run(0, "sync", lighthouse+" is current", ".bahamas.lock is current")
	if p.state() != state {
		t.Error("a second run changed something")
	}

	// The output is the same as without a manifest.
	other := t.TempDir()
	if code, _, stderr := run(example("sync", "files", other, "--target", "claude-md", "--outputs-only")...); code != 0 {
		t.Fatal(stderr)
	}
	if data, _ := os.ReadFile(filepath.Join(other, lighthouse)); string(data) != p.read(lighthouse) {
		t.Error("the output differs from that of the form without a manifest")
	}

	// An output was edited or is missing.
	p.replace(p.path(lighthouse), "Every change", "No change")
	p.run(0, "sync", lighthouse+" is written", ".bahamas.lock is current")
	if err := os.Remove(p.path(lighthouse)); err != nil {
		t.Fatal(err)
	}
	p.run(0, "upgrade", lighthouse+" is written", ".bahamas.lock is current")
	if p.state() != state {
		t.Error("the output was not restored")
	}

	// A newer commit reaches the repository with upgrade only.
	p.change("process/process.md", "Every change", "Each change")
	second := p.commit()
	p.run(0, "sync", lighthouse+" is current")
	p.run(0, "upgrade", "From lighthouse ", first[:12], "to lighthouse ", second[:12], lighthouse+" is written")
	if !strings.Contains(p.read(lighthouse), "Each change") {
		t.Error("the new text did not arrive")
	}

	// The history of the source is rewritten, and none of the files that are read changes.
	before := p.read(".bahamas.lock")
	p.git("commit", "--quiet", "--amend", "--message=again")
	third := p.git("rev-parse", "HEAD")
	p.run(0, "upgrade", lighthouse+" is current", ".bahamas.lock is written")
	if got := p.read(".bahamas.lock"); got != strings.Replace(before, second, third, 1) {
		t.Errorf("more than the commit changed:\n%s", got)
	}
}

func TestVersions(t *testing.T) {
	p := newProject(t)
	set := func(from, to string) {
		t.Helper()
		p.change("process/process.toml", `version = "`+from+`"`, `version = "`+to+`"`)
		p.commit()
	}
	text, _ := os.ReadFile(filepath.Join(p.source, "process/process.toml"))
	_, rest, _ := strings.Cut(string(text), `version = "`)
	version, _, _ := strings.Cut(rest, `"`)
	set(version, "1.9.0")
	p.run(0, "upgrade")
	set("1.9.0", "1.10.0")
	if out := p.run(0, "upgrade", "From lighthouse 1.9.0", "to lighthouse 1.10.0"); strings.Contains(out, "older") {
		t.Errorf("1.10.0 is not older than 1.9.0:\n%s", out)
	}
	set("1.10.0", "1.2.0")
	p.run(0, "upgrade", "The version is older than before")
	set("1.2.0", "2.0.0")
	state := p.state()
	p.run(1, "upgrade", "to lighthouse 2.0.0", "nothing was written", "bahamas upgrade --major")
	p.run(0, "sync")
	if p.state() != state {
		t.Error("a new major version was written without --major")
	}
	p.run(0, "upgrade --major", lighthouse+" is written")
	set("2.0.0", "1.0.0")
	p.run(0, "upgrade", "older")

	// The versions of two processes have nothing to do with each other.
	p.change("process/process.toml", `name = "lighthouse"`, `name = "harbour"`)
	set("1.0.0", "3.0.0")
	p.run(0, "upgrade", "Another process: from lighthouse 1.0.0", "to harbour 3.0.0")
}

func TestVersionOfBahamas(t *testing.T) {
	p := newProject(t)
	before := thisVersion
	defer func() { thisVersion = before }()
	thisVersion = func() string { return "v1" }
	p.run(0, "upgrade")
	state := p.state()
	thisVersion = func() string { return "v2" }
	p.run(0, "upgrade", ".bahamas.lock is current")
	p.run(0, "sync", ".bahamas.lock is current")
	if p.state() != state {
		t.Error("another version of bahamas alone changed the lock")
	}
	p.commit()
	p.run(0, "upgrade", ".bahamas.lock is written")
	if !strings.Contains(p.read(".bahamas.lock"), `bahamas = "v2"`) {
		t.Error("the lock does not name the version that wrote it")
	}
}

func TestChangedManifest(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")

	// Targets, tags and parameters need no new commit.
	const params = "\n[params.github]\nrepo = \"example/other\"\n"
	locked := p.git("rev-parse", "HEAD")
	p.commit()
	for _, command := range []string{"sync", "upgrade"} {
		p.manifest(`targets = ["claude-md", "agents-md"]`+"\ntags = [\"website\", \"translations\"]", params)
		p.run(0, command, "AGENTS.md is written", lighthouse+" is written", ".bahamas.lock is written")
		lock := p.read(".bahamas.lock")
		for _, s := range []string{`targets = ["agents-md", "claude-md"]`, `tags = ["translations", "website"]`, "[params.github]\nrepo = \"example/other\"", `"AGENTS.md" = "`} {
			if !strings.Contains(lock, s) {
				t.Errorf("%s: the lock has no %s:\n%s", command, s, lock)
			}
		}
		if strings.Contains(lock, locked) != (command == "sync") {
			t.Errorf("%s: wrong commit in the lock:\n%s", command, lock)
		}
		if !strings.Contains(p.read("AGENTS.md"), "example/other") {
			t.Errorf("%s: the parameter is not used", command)
		}

		// The order and comments have no meaning.
		state := p.state()
		p.manifest("# comment\ntags = [\"translations\", \"website\"]\ntargets = [\"agents-md\", \"claude-md\"]", params)
		p.run(0, command, ".bahamas.lock is current")
		p.manifest(`targets = ["claude-md", "agents-md"]`+"\ntags = [\"website\", \"translations\"]", params)
		if p.state() != state {
			t.Errorf("%s: the order in the manifest changed something", command)
		}

		// Back to one target: the other file is named, not deleted.
		p.manifest(`targets = ["claude-md"]`, "")
		p.run(1, command, "To do by hand: remove the part of AGENTS.md", ".bahamas.lock is written")
		p.run(1, command, "To do by hand: remove the part of AGENTS.md", ".bahamas.lock is current")
		if err := os.Remove(p.path("AGENTS.md")); err != nil {
			t.Fatal(err)
		}
		p.run(0, command)
	}

	// Another place of the source needs upgrade.
	p.git("branch", "other")
	p.git("mv", "process", "moved")
	p.change("bindings/bare.toml", `name = "bare"`, `name = "plain"`)
	p.commit()
	for _, c := range [][2]string{
		{`process = "process"`, `process = "moved"`},
		{`binding = "bindings/files.toml"`, `binding = "bindings/bare.toml"`},
		{`/source"`, `/source/.git"`},
	} {
		p.replace(p.path(".bahamas.toml"), c[0], c[1])
		p.stops("sync", "[source] in .bahamas.toml is not the one in .bahamas.lock; run bahamas upgrade")
		p.run(0, "upgrade", ".bahamas.lock is written")
		p.run(0, "sync", ".bahamas.lock is current")
	}
	p.replace(p.path(".bahamas.toml"), `ref = "main"`, `ref = "other"`)
	p.replace(p.path(".bahamas.toml"), `process = "moved"`, `process = "process"`)
	p.stops("sync", "run bahamas upgrade")
	p.run(0, "upgrade")
	p.replace(p.path(".bahamas.toml"), `ref = "other"`, `ref = "gone"`)
	p.stops("upgrade", `no tag and no branch "gone"`)
}

func TestEditedLock(t *testing.T) {
	p := newProject(t)
	old := p.git("rev-parse", "HEAD")
	p.change("process/process.md", "Every change", "Each change")
	p.commit()
	p.run(0, "upgrade")
	good := p.read(".bahamas.lock")
	line := func(start string) string {
		_, rest, ok := strings.Cut(good, "\n"+start)
		if !ok {
			t.Fatalf("no line starts with %s", start)
		}
		rest, _, _ = strings.Cut(rest, "\n")
		return start + rest
	}
	zeros := `"` + strings.Repeat("0", 64) + `"`

	for name, c := range map[string][3]string{
		"commit":  {line("commit = "), `commit = "` + old + `"`, "do not have the digests in .bahamas.lock: process."},
		"process": {line("output = ") + "\n" + line("sha256 = "), line("output = ") + "\nsha256 = " + zeros, ": process."},
		"adapter": {line("files = "), "files = " + zeros, ": adapters."},
		"builtin": {`github = "builtin"`, "github = " + zeros, ": adapters."},
		"binding": {"name = \"files\"\n" + line("sha256 = \""+digestOf(t, filepath.Join(p.source, "bindings/files.toml"))), "name = \"files\"\nsha256 = " + zeros, ": binding."},
		"missing": {line("commit = "), `commit = "` + strings.Repeat("1", 40) + `"`, "does not have the commit"},
	} {
		if !strings.Contains(good, c[0]) {
			t.Fatalf("%s: the lock has no %q", name, c[0])
		}
		edit(t, p.path(".bahamas.lock"), to(strings.Replace(good, c[0], c[1], 1)))
		p.stops("sync", c[2])
		p.run(0, "upgrade", ".bahamas.lock is written")
		if p.read(".bahamas.lock") != good {
			t.Errorf("%s: upgrade did not restore the lock", name)
		}
	}
	// What follows from the source is written again.
	for name, c := range map[string][2]string{
		"outputs": {line(`"` + lighthouse), `"` + lighthouse + `" = ` + zeros},
		"extra":   {line(`"` + lighthouse), line(`"`+lighthouse) + "\n\"MORE.md\" = " + zeros},
		"version": {line("version = "), `version = "1.0.1"`},
		"binding": {`name = "files"`, `name = "other"`},
		"comment": {"# Written", "# Edited"},
	} {
		for _, command := range []string{"sync", "upgrade"} {
			edit(t, p.path(".bahamas.lock"), to(strings.Replace(good, c[0], c[1], 1)))
			p.run(0, command, ".bahamas.lock is written", lighthouse+" is current")
			if p.read(".bahamas.lock") != good {
				t.Errorf("%s: %s did not restore the lock", name, command)
			}
		}
	}
	// CRLF is no difference.
	edit(t, p.path(".bahamas.lock"), to(strings.ReplaceAll(good, "\n", "\r\n")))
	p.run(0, "sync", ".bahamas.lock is current")
}

func TestUnreadableFiles(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	manifest, lock := p.read(".bahamas.toml"), p.read(".bahamas.lock")
	for name, c := range map[string][3]string{
		"manifest":        {".bahamas.toml", "nope", ".bahamas.toml:1:"},
		"manifest format": {".bahamas.toml", strings.Replace(manifest, "format = 0", "format = 7", 1), ".bahamas.toml:1: format must be 0"},
		"lock":            {".bahamas.lock", "<<<<<<< HEAD\n" + lock, "delete it and run bahamas upgrade"},
		"lock format":     {".bahamas.lock", strings.Replace(lock, "format = 0", "format = 7", 1), ".bahamas.lock:2: format must be 0"},
	} {
		edit(t, p.path(".bahamas.toml"), to(manifest))
		edit(t, p.path(".bahamas.lock"), to(lock))
		edit(t, p.path(c[0]), to(c[1]))
		p.stops("sync", c[2])
		p.stops("upgrade", c[2])
		if name == "lock format" && strings.Contains(p.run(2, "sync"), "delete it") {
			t.Error("a lock of a newer version is not to be deleted")
		}
	}
	if err := os.Remove(p.path(".bahamas.toml")); err != nil {
		t.Fatal(err)
	}
	if out := p.run(2, "upgrade", ".bahamas.toml does not exist; create it"); strings.Contains(out, "--process") {
		t.Errorf("upgrade has no argument --process:\n%s", out)
	}
	p.run(2, "upgrade --nope", "nope")
	p.run(2, "upgrade --major x", `unexpected argument "x"`)
	p.run(2, "sync --source=", "--source needs a directory")
}

func TestSourceDoesNotCompile(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	p.change("process/process.md", "Every change", "{{nope.nope}} Every change")
	p.commit()
	p.stops("upgrade", "in commit ", "process/process.md:", "nope")
	p.run(0, "sync")
	p.manifest(`targets = ["claude-md"]`+"\ntags = [\"nope\"]", "")
	p.stops("sync", "has no tag nope")
	p.manifest(`targets = ["claude-md"]`, "\n[params.nope]\nrepo = \"x\"\n")
	p.stops("sync", "parameter nope.repo")
}

func TestCheckoutAsSource(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	state := p.state()
	clone := filepath.Join(t.TempDir(), "clone")
	p.git("clone", "--quiet", p.source, clone)
	edit(t, filepath.Join(clone, "process", "process.md"), to("not committed\n"))
	p.change("process/process.md", "Every change", "Each change")
	p.commit()
	p.server.Close()
	if err := os.RemoveAll(filepath.Join(os.Getenv("HOME"), "bahamas")); err != nil {
		t.Fatal(err)
	}

	p.run(0, "sync --source "+clone, ".bahamas.lock is current")
	if p.state() != state {
		t.Error("the checkout gives something else")
	}
	p.stops("sync --source "+t.TempDir(), "is not a Git repository")
	p.stops("upgrade", "git ls-remote")
	if code, _, stderr := run("upgrade", "--source", clone); code != 2 || !strings.Contains(stderr, "source") {
		t.Errorf("upgrade accepts --source: %d, %s", code, stderr)
	}
}

func TestLeftToDoByHand(t *testing.T) {
	p := newProject(t)
	p.manifest(`targets = ["agents-md", "claude-md"]`, "")
	edit(t, p.path("CLAUDE.md"), to("Nothing\n"))
	edit(t, p.path("AGENTS.md"), to("Mine\n"))
	p.run(1, "upgrade", "add this line to CLAUDE.md", "AGENTS.md has no markers", ".bahamas.lock is written")
	if p.read("AGENTS.md") != "Mine\n" {
		t.Error("AGENTS.md without markers was changed")
	}
	lock := p.read(".bahamas.lock")
	p.run(1, "sync", "add this line to CLAUDE.md", "AGENTS.md has no markers", ".bahamas.lock is current")

	// With the markers in place, the lock already has the digest of the part.
	edit(t, p.path("AGENTS.md"), to("Mine\n<!-- bahamas:process-begin -->\n<!-- bahamas:process-end -->\nToo"))
	edit(t, p.path("CLAUDE.md"), to("@"+lighthouse+"\n"))
	p.run(0, "sync", "AGENTS.md is written", ".bahamas.lock is current")
	if p.read(".bahamas.lock") != lock {
		t.Error("the digest depends on the text around the markers")
	}

	// Markers that a person has put there are not left over.
	p.manifest(`targets = ["claude-md"]`, "")
	p.run(1, "sync", "remove the part of AGENTS.md")
	edit(t, p.path("AGENTS.md"), to("<!-- bahamas:process-begin -->\n<!-- bahamas:process-end -->\n"))
	p.run(0, "sync")

	// The process gets another name for its output.
	p.change("process/process.toml", `output = "`+lighthouse+`"`, `output = "HARBOUR.md"`)
	p.commit()
	edit(t, p.path("CLAUDE.md"), to("@HARBOUR.md\n"))
	p.run(1, "upgrade", "HARBOUR.md is written", "To do by hand: delete "+lighthouse)

	// Only upper and lower case change. On some systems that is the same file.
	p.change("process/process.toml", `output = "HARBOUR.md"`, `output = "Harbour.md"`)
	p.commit()
	edit(t, p.path("CLAUDE.md"), to("@Harbour.md\n"))
	if out := p.run(0, "upgrade"); strings.Contains(out, "delete") {
		t.Errorf("the file that is needed is to be deleted:\n%s", out)
	}
}

func TestFailedWriteKeepsTheLock(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	p.manifest(`targets = ["claude-md", "cursor-rules"]`, "")
	edit(t, p.path(".cursor"), to("a file in the way"))
	p.stops("sync", ".cursor")
	p.stops("upgrade", ".cursor")
	if err := os.Remove(p.path(".cursor")); err != nil {
		t.Fatal(err)
	}
	p.manifest(`targets = ["agents-md", "claude-md"]`, "")
	if err := os.Symlink("nowhere", p.path("AGENTS.md")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	p.replace(p.path(lighthouse), "Every change", "No change")
	p.stops("sync", "nowhere")
	p.stops("upgrade", "nowhere")
}

// Someone else's branch can contain links and choose the text. It must not reach other files.
func TestLinksLeadNowhereElse(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	outside := t.TempDir()
	profile := filepath.Join(outside, "profile")
	edit(t, profile, to("mine\n"))
	link := func(to, name string) {
		t.Helper()
		os.Remove(p.path(name))
		if err := os.Symlink(to, p.path(name)); err != nil {
			t.Skip("no symbolic links here:", err)
		}
	}
	untouched := func() {
		t.Helper()
		if data, _ := os.ReadFile(profile); string(data) != "mine\n" {
			t.Errorf("the file outside is now\n%s", data)
		}
		if entries, _ := os.ReadDir(outside); len(entries) != 1 {
			t.Errorf("the directory outside has %v", entries)
		}
	}
	link(profile, lighthouse)
	p.stops("sync", lighthouse+" leads out of the directory through a symbolic link")
	p.stops("upgrade", "remove the link")
	untouched()

	if err := os.Remove(p.path(lighthouse)); err != nil {
		t.Fatal(err)
	}
	p.manifest(`targets = ["cursor-rules"]`, "")
	link(outside, ".cursor")
	p.stops("sync", ".cursor/rules/lighthouse.mdc leads out")
	untouched()

	// A hook of git is inside, and git would run it.
	hook := p.path(".git/hooks/post-checkout")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	edit(t, hook, to("mine\n"))
	p.manifest(`targets = ["claude-md"]`, "")
	link(filepath.Join(".git", "hooks", "post-checkout"), lighthouse)
	p.stops("sync", lighthouse+" is or leads to a file of git")

	// A link inside of the repository stays, and the file it leads to is written.
	if err := os.Remove(p.path(".cursor")); err != nil {
		t.Fatal(err)
	}
	p.manifest(`targets = ["claude-md"]`, "")
	if err := os.Mkdir(p.path("docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	edit(t, p.path("docs/process.md"), to(""))
	link(filepath.Join("docs", "process.md"), lighthouse)
	p.run(0, "sync", lighthouse+" is written")
	t.Chdir(p.root)
	link(p.path("docs/process.md"), lighthouse)
	edit(t, p.path("docs/process.md"), to(""))
	if code, _, stderr := run("sync"); code != 0 {
		t.Errorf("an absolute link to a file inside: %s", stderr)
	}
	link("gone", lighthouse)
	p.stops("sync", lighthouse+": a symbolic link on the way cannot be followed")
	link(p.path("docs/process.md"), lighthouse)
	if info, err := os.Lstat(p.path(lighthouse)); err != nil || info.Mode()&os.ModeSymlink == 0 || !strings.Contains(p.read("docs/process.md"), "Compiled by bahamas") {
		t.Errorf("the link was not followed: %v", err)
	}
}

func TestMessagesControlNoTerminal(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	manifest, lock := p.read(".bahamas.toml"), p.read(".bahamas.lock")
	zeros := `"` + strings.Repeat("0", 64) + `"`
	for name, c := range map[string][3]string{
		"key":     {manifest + "\"x\\u001b[2J\" = 1\n", lock, `x\x1b[2J`},
		"adapter": {manifest + "[params.\"a\\u001b\"]\n", lock, `a\x1b`},
		"output":  {manifest, lock + "\"a\\u001b\\u202eb\" = " + zeros + "\n", `delete a\u001b\u202eb`},
	} {
		edit(t, p.path(".bahamas.toml"), to(c[0]))
		edit(t, p.path(".bahamas.lock"), to(c[1]))
		if name == "output" {
			if err := os.WriteFile(p.path("a\u001b\u202eb"), []byte("<!-- Compiled by bahamas: x -->\n"), 0o644); err != nil {
				continue // Windows has no such names
			}
		}
		_, stdout, stderr := run("sync", "--out", p.root)
		if _, _, unknown := run("adapter", "check", "a\u001bb"); strings.Contains(unknown, "\u001b") {
			t.Errorf("a name from the command line is printed raw: %q", unknown)
		}
		if out := stdout + stderr; strings.ContainsAny(out, "\u001b\u202e") || !strings.Contains(out, c[2]) {
			t.Errorf("%s: got %q", name, out)
		}
	}
}

func digestOf(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// The form without a manifest works as before, also where there is one.
func TestManifestIsIgnored(t *testing.T) {
	p := newProject(t)
	edit(t, p.path(".bahamas.toml"), to("nope"))
	p.run(0, "sync --process "+examples+"process --binding "+examples+"bindings/bare.toml --target claude-md", lighthouse+" is written")
	if _, err := os.Stat(p.path(".bahamas.lock")); err == nil {
		t.Error("a lock was written")
	}
}
