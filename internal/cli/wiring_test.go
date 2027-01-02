package cli

import (
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.nassau-records.de/bahamas/internal/sshsig/sshsigtest"
)

const (
	packed   = "adapters/files/claude-code/" // in the source
	hooksDir = ".claude/hooks/files/"
	skillDir = ".claude/skills/new-ticket/"
	script   = hooksDir + "open-tickets.sh"
	settings = ".claude/settings.json"

	ignoreLines = "/.files/cache\n/.files/.cache-*.tmp\n" // for generates of the package
)

// wiredFixture is a repository that uses the package of the example adapter.
type wiredFixture struct {
	*fixture
	signer sshsigtest.Signer
}

// newWired changes nothing in the repository yet.
func newWired(t *testing.T) *wiredFixture {
	t.Helper()
	p := &wiredFixture{newSource(t, examples), sshsigtest.New()}
	p.change(packed+"wiring.toml", "\n[[hook]]", "generates = [\".files/cache\", \".files/.cache-*.tmp\"]\nmachine = \"The command grep.\"\n\n[[hook]]")
	p.sign("files")
	p.commit()
	p.wire(p.key("files"))
	edit(t, p.path("CLAUDE.md"), to("@"+lighthouse+"\n"))
	edit(t, p.path(".gitignore"), to(ignoreLines))
	return p
}

// wire writes a manifest with wiring and the lines of [signers].
func (p *wiredFixture) wire(signers string) {
	p.t.Helper()
	p.manifest("targets = [\"claude-md\"]\nwiring = [\"claude-code\"]", "\n[signers]\n"+signers)
}

func (p *wiredFixture) key(name string) string {
	return name + " = \"" + p.signer.PublicKey() + "\"\n"
}

// sign signs the package of an adapter in the source as it is now.
func (p *wiredFixture) sign(adapter string) {
	p.t.Helper()
	dir := filepath.Join(p.source, "adapters", adapter)
	code, text, stderr := run("adapter", "digest", dir)
	if code != 0 {
		p.t.Fatal(stderr)
	}
	edit(p.t, filepath.Join(dir, "claude-code", "package.sig"), to(string(p.signer.Sign("bahamas-package", text))))
}

func (p *wiredFixture) write(name, text string) {
	p.t.Helper()
	p.mkdir(filepath.Dir(name))
	edit(p.t, p.path(name), to(text))
}

func (p *wiredFixture) remove(name string) {
	p.t.Helper()
	if _, err := os.Lstat(p.path(name)); err != nil {
		p.t.Fatal(err)
	}
	if err := os.RemoveAll(p.path(name)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *wiredFixture) link(to, name string) {
	p.t.Helper()
	if err := os.Symlink(to, p.path(name)); err != nil {
		p.t.Skip("no symbolic links here:", err)
	}
}

// files returns the content of all files.
func (p *wiredFixture) files() map[string]string {
	p.t.Helper()
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS(p.root), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files[name] = p.read(name)
		}
		return err
	})
	if err != nil {
		p.t.Fatal(err)
	}
	return files
}

// restore makes the repository what it was.
func (p *wiredFixture) restore(files map[string]string) {
	p.t.Helper()
	entries, err := os.ReadDir(p.root)
	if err != nil {
		p.t.Fatal(err)
	}
	for _, e := range entries {
		p.remove(e.Name())
	}
	for name, text := range files {
		p.write(name, text)
	}
}

// An entry for the settings and its group, as others and as Bahamas write them.
const (
	ownGroup = `{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo own"}]}`
	oldGroup = `{"hooks": [{"type": "command", "command": "bash \"$CLAUDE_PROJECT_DIR\"/.claude/hooks/gone/x.sh # bahamas"}]}`
)

// change is what somebody does to a repository.
type change func(p *wiredFixture)

func in(name, old, new string) change {
	return func(p *wiredFixture) { p.t.Helper(); p.replace(p.path(name), old, new) }
}

func written(name, text string) change { return func(p *wiredFixture) { p.write(name, text) } }

func removed(names ...string) change {
	return func(p *wiredFixture) {
		for _, name := range names {
			p.remove(name)
		}
	}
}

// linked puts a link in the place of a file or directory.
func linked(name, to string) change {
	return func(p *wiredFixture) { p.t.Helper(); p.remove(name); p.link(to, name) }
}

// Each row of the table in the plan of the wiring, for a repository that is wired and was then changed.
func TestWiringRows(t *testing.T) {
	wired := newWired(t)
	wired.run(0, "upgrade")
	good := wired.files()
	const (
		another   = " does not have the content that belongs there."
		missing   = " does not exist."
		isWritten = " is written."
		entries   = settings + " does not have the current entries of bahamas."
		mark      = "exists, but its .gitattributes does not say that bahamas has written it"
		link      = "is a symbolic link, which bahamas does not follow here"
		toIgnore  = "add this line to .gitignore, because a hook writes the file and nobody may commit it:\n\n/.files/cache\n"
		toIgnore2 = "add this line to .gitignore, because a hook writes files with such names and nobody may commit them:\n\n/.files/.cache-*.tmp\n"
	)
	slots := make(chan struct{}, 8)
	var done sync.WaitGroup
	defer done.Wait()
	for _, row := range []struct {
		name   string
		change change
		code   int // of sync and upgrade; 0 means that they repair it, and 2 that they write nothing
		says   string
		check  int // of both forms of check
		finds  string
	}{
		{"nothing", func(*wiredFixture) {}, 0, settings + " is current.", 0, "Wired for claude-code: the package files 0.1.0."},

		{"changed script", in(script, "tickets/", "elsewhere/"), 0, script + isWritten, 1, script + another},
		{"changed signature", in(hooksDir+"package.sig", "\nU", "\nV"), 0, hooksDir + "package.sig" + isWritten, 1, hooksDir + "package.sig" + another},
		{"changed wiring.toml", in(hooksDir+"wiring.toml", "timeout = 5", "timeout = 6"), 0, hooksDir + "wiring.toml" + isWritten, 1, hooksDir + "wiring.toml" + another},
		{"changed skill", in(skillDir+"SKILL.md", "\n", "\n\n"), 0, skillDir + "SKILL.md" + isWritten, 1, skillDir + "SKILL.md" + another},
		{"changed attributes", in(skillDir+".gitattributes", "eol=lf", "eol=crlf"), 0, skillDir + ".gitattributes" + isWritten, 1, skillDir + ".gitattributes" + another},
		{"line ends of a script", in(script, "\n", "\r\n"), 0, script + isWritten, 1, script + another},
		{"missing script", removed(script), 0, script + isWritten, 1, script + missing},
		{"missing signature", removed(hooksDir + "package.sig"), 0, hooksDir + "package.sig" + isWritten, 1, hooksDir + "package.sig" + missing},
		{"missing wiring.toml", removed(hooksDir + "wiring.toml"), 0, hooksDir + "wiring.toml" + isWritten, 1, hooksDir + "wiring.toml" + missing},
		{"missing skill", removed(skillDir), 0, skillDir + "SKILL.md" + isWritten, 1, skillDir + "SKILL.md" + missing},
		{"nothing is there", removed(".claude"), 0, script + isWritten, 1, hooksDir + "wiring.toml" + missing},

		{"file too many", written(hooksDir+"more.sh", ""), 1, "delete or move " + hooksDir + "more.sh.", 1, "delete or move " + hooksDir + "more.sh."},
		{"file too many in a skill", written(skillDir+"lib/more.py", ""), 1, "delete or move " + skillDir + "lib/more.py.", 1, "delete or move " + skillDir + "lib/more.py."},

		{"changed entry", in(settings, `"timeout": 5`, `"timeout": 6`), 0, settings + isWritten, 1, entries},
		{"missing entry", written(settings, "{}"), 0, settings + isWritten, 1, entries},
		{"missing settings", removed(settings), 0, settings + isWritten, 1, settings + missing},
		{"entry of a package that is gone", in(settings, `"SessionStart": [`, `"SessionStart": [`+oldGroup+`,`), 0, settings + isWritten, 1, entries},
		{"settings are no JSON", written(settings, "{\n} // comment"), 2, settings + ":2: ", 2, settings + ":2: "},
		{"settings with a key twice", in(settings, "{", `{"a": 1, "a": 2,`), 2, `the key "a" twice`, 2, `the key "a" twice`},
		{"disableAllHooks", in(settings, "{", `{"disableAllHooks": true,`), 1, "remove disableAllHooks from " + settings, 1, "remove disableAllHooks from " + settings},

		{"no .gitignore", removed(".gitignore"), 1, toIgnore, 1, toIgnore},
		{"path not in .gitignore", written(".gitignore", "# /.files/cache\n.files/\n/.files/cache/x\n!/.files/cache\n"), 1, toIgnore, 1, toIgnore},
		{"no .gitignore for the pattern", removed(".gitignore"), 1, toIgnore2, 1, toIgnore2},
		{"no line for the pattern", written(".gitignore", "/.files/cache\n"), 1, toIgnore2, 1, toIgnore2},
		{"similar lines", written(".gitignore", "/.files/cache\n/.files/.cache-.tmp\n/.files/.cache-*.tmp/x\n/.files/.cache-*.md\n#/.files/.cache-*.tmp\n"), 1, toIgnore2, 1, toIgnore2},
		{"wider patterns", written(".gitignore", "/.files/cache\n/.files/\n/.files/*.tmp\n/.files/.cache-*\n*.tmp\n"), 1, toIgnore2, 1, toIgnore2},

		{"skill that is not used", written(".claude/skills/old/.gitattributes", "# Written by bahamas from the package files. x"), 1, "delete the directory .claude/skills/old.", 1, "delete the directory .claude/skills/old."},
		{"package that is not used", written(".claude/hooks/old/.gitattributes", "# Written by bahamas from the package old. x"), 1, "delete the directory .claude/hooks/old.", 1, "delete the directory .claude/hooks/old."},

		{"no mark", removed(hooksDir + ".gitattributes"), 2, ".claude/hooks/files: " + mark, 2, ".claude/hooks/files: " + mark},
		{"skill without a mark", written(skillDir+".gitattributes", "* text\n"), 2, ".claude/skills/new-ticket: " + mark, 2, ".claude/skills/new-ticket: " + mark},
		{"link to a script", linked(script, "wiring.toml"), 2, script + ": " + link, 2, script + ": " + link},
		{"link to a directory", linked(".claude/skills/new-ticket", "../hooks/files"), 2, ".claude/skills/new-ticket: " + link, 2, ".claude/skills/new-ticket: " + link},
		{"link to all", func(p *wiredFixture) {
			if err := os.Rename(p.path(".claude"), p.path("elsewhere")); err != nil {
				p.t.Fatal(err)
			}
			p.link("elsewhere", ".claude")
		}, 2, ".claude: " + link, 2, ".claude: " + link},
		{"link to the settings", linked(settings, "../CLAUDE.md"), 2, settings + ": " + link, 2, settings + ": " + link},
		{"link to .gitignore", linked(".gitignore", "CLAUDE.md"), 2, ".gitignore: " + link, 2, ".gitignore: " + link},

		{"no signer", func(p *wiredFixture) { p.wire("") }, 2, "signers.files is missing in .bahamas.toml", 2, "signers.files is missing in .bahamas.toml"},
		{"signer too many", func(p *wiredFixture) { p.wire(p.key("files") + p.key("other")) }, 2, "signers.other in .bahamas.toml is for a package that is not used", 2, "signers.other in .bahamas.toml is for a package that is not used"},
	} {
		slots <- struct{}{}
		done.Go(func() {
			defer func() { <-slots }()
			t.Run(row.name, func(t *testing.T) {
				// The rows run at the same time, each command in a repository of its own.
				fresh := func() *wiredFixture {
					p := *wired
					p.fixture = &fixture{t, wired.source, t.TempDir(), wired.server}
					p.restore(good)
					row.change(&p)
					return &p
				}
				p := fresh()
				for _, command := range []string{full + " --offline", short} {
					out := p.check(command, row.check, row.finds)
					if n := strings.Count(out, row.finds); n != 1 {
						t.Errorf("%s says it %d times:\n%s", command, n, out)
					}
					if offers := strings.Contains(out, "To write the files, run:"); offers != (row.check == 1 && row.code == 0) {
						t.Errorf("%s: whether sync helps is not right:\n%s", command, out)
					}
				}
				for _, command := range []string{"sync", "upgrade"} {
					p := fresh()
					if row.code == 2 {
						p.stops(command, row.says)
						continue
					}
					want := p.files()
					if row.code == 0 {
						want = good
					}
					p.run(row.code, command, row.says)
					if !maps.Equal(p.files(), want) {
						t.Errorf("after %s:\n%s", command, p.state())
					}
				}
			})
		})
	}
}

// What only the short form can say, because it has no source: the lock and the files were changed together.
func TestShortCheckDoesNotBelieveTheLock(t *testing.T) {
	p := newWired(t)
	p.run(0, "upgrade")
	before := p.files()
	const doesNotFit = "package.sig of the package files does not fit the package"
	relock := func(name string, change func()) {
		t.Helper()
		before := digestOf(t, p.path(name))
		change()
		p.replace(p.path(".bahamas.lock"), before, digestOf(t, p.path(name)))
	}

	relock(script, func() { p.replace(p.path(script), "tickets/", "elsewhere/") })
	if out := p.check(short, 1, doesNotFit, "bahamas sync"); strings.Contains(out, script) {
		t.Errorf("the digest in the lock is that of the script:\n%s", out)
	}
	p.check(full, 1, script+" does not have the content", ".bahamas.lock is not what sync would write")

	// The entry follows from wiring.toml, so both have to be changed.
	p.restore(before)
	relock(hooksDir+"wiring.toml", func() { p.replace(p.path(hooksDir+"wiring.toml"), "timeout = 5", "timeout = 6") })
	p.check(short, 1, doesNotFit, "does not have the current entries")
	p.replace(p.path(settings), `"timeout": 5`, `"timeout": 6`)
	if out := p.check(short, 1, doesNotFit); strings.Contains(out, "entries") {
		t.Errorf("the entries follow from wiring.toml:\n%s", out)
	}

	// Another key, for the same files.
	p.restore(before)
	good := p.signer
	p.signer = sshsigtest.New()
	p.wire(p.key("files"))
	p.check(short, 1, "package.sig of the package files is by the key ")
	p.check(full, 2, "package.sig of the package files is by the key ")
	p.stops("sync", "in commit ", "package.sig of the package files is by the key ")
	p.signer = good

	// Lines of the lock alone.
	p.restore(before)
	lock := p.read(".bahamas.lock")
	zeros := `"` + strings.Repeat("0", 64) + `"`
	_, digest, _ := strings.Cut(lock, "[packages]\nfiles = ")
	digest, _, _ = strings.Cut(digest, "\n")
	p.replace(p.path(".bahamas.lock"), digest, zeros)
	p.check(short, 1, "The package files does not have the digest in .bahamas.lock")
	p.check(full, 2, "do not have the digests in .bahamas.lock: packages.")
	p.stops("sync", "do not have the digests in .bahamas.lock: packages.")
	p.run(0, "upgrade", ".bahamas.lock is written")
	if p.read(".bahamas.lock") != lock {
		t.Error("upgrade did not restore the lock")
	}
	line := `"` + script + `" = "` + digestOf(t, p.path(script)) + "\"\n"
	p.replace(p.path(".bahamas.lock"), line, "")
	p.check(short, 1, script+" is not in [outputs]")
	p.check(full, 1, "+"+`"`+script)
	edit(t, p.path(".bahamas.lock"), to(strings.Replace(lock, line, line+`".claude/hooks/files/x.sh" = `+zeros+"\n", 1)))
	p.check(short, 1, ".claude/hooks/files/x.sh is in [outputs] of .bahamas.lock, but no target writes it")
	p.run(0, "sync", ".bahamas.lock is written")
	if p.read(".bahamas.lock") != lock {
		t.Error("sync did not restore the lock")
	}
}

// If the content of a package is not known, nothing that follows from it is reported, above all no
// directory to delete.
func TestShortCheckOfADefectivePackage(t *testing.T) {
	p := newWired(t)
	p.run(0, "upgrade")
	before := p.files()
	for name, c := range map[string]struct {
		change func()
		want   []string
	}{
		"missing":  {func() { p.remove(hooksDir + "wiring.toml") }, []string{hooksDir + "wiring.toml does not exist."}},
		"defects":  {func() { p.replace(p.path(hooksDir+"wiring.toml"), "timeout = 5", "timeout = 0") }, []string{hooksDir + "wiring.toml:", "hook.timeout is required"}},
		"all gone": {func() { p.remove(".claude/hooks/files") }, []string{hooksDir + "wiring.toml does not exist.", hooksDir + "package.sig does not exist."}},
		"no name": {func() {
			p.remove(hooksDir + "wiring.toml")
			edit(t, p.path(skillDir+".gitattributes"), to("# Written by bahamas from the package ???\n"))
		}, []string{hooksDir + "wiring.toml does not exist."}},
	} {
		p.restore(before)
		c.change()
		out := p.check(short, 1, append(c.want, "nothing else about the package files was compared", "bahamas sync")...)
		for _, s := range []string{"delete", "entries", "no target", "Wired", script} {
			if strings.Contains(out, s) {
				t.Errorf("%s: the report has %q:\n%s", name, s, out)
			}
		}
		// What others have done is found nevertheless.
		p.write(".claude/hooks/old/.gitattributes", "# Written by bahamas from the package old. x")
		p.check(short, 1, "delete the directory .claude/hooks/old.")
		p.write(settings, "nope")
		p.check(short, 2, settings+":1:")
	}

	// A defect of another file is named with its line, and the signature does not fit because of it.
	p.restore(before)
	p.replace(p.path(script), "\n", "\r\n")
	if out := p.check(short, 1, script+":1: contains a carriage return"); strings.Contains(out, "does not fit") {
		t.Errorf("one cause is reported twice:\n%s", out)
	}
}

func TestWiringInTheManifest(t *testing.T) {
	p := newWired(t)
	p.manifest(`targets = ["claude-md"]`, "")
	p.run(0, "upgrade")
	unwired := p.state()
	if strings.Contains(p.read(".bahamas.lock"), "wiring") || strings.Contains(p.read(".bahamas.lock"), "[packages]") {
		t.Errorf("the lock has something about wiring:\n%s", p.read(".bahamas.lock"))
	}
	const other = "wiring in .bahamas.toml is not the one in .bahamas.lock; run bahamas upgrade"

	// Turned on.
	p.wire(p.key("files"))
	p.stops("sync", other)
	for _, command := range []string{full, short} {
		if out := p.check(command, 1, other); strings.Contains(out, lighthouse) {
			t.Errorf("%s goes on:\n%s", command, out)
		}
	}
	p.write(settings, `{"hooks": {"SessionStart": [`+ownGroup+`]}}`)
	p.run(0, "upgrade", script+" is written", settings+" is written")
	p.checks(0)

	// Turned off: the entries go, and the directories are for a person.
	p.manifest(`targets = ["claude-md"]`, "")
	p.stops("sync", other)
	p.checks(1, other)
	before := p.files()
	p.write(settings, "nope")
	p.stops("upgrade", settings+":1:")
	p.restore(before)
	left := []string{"delete the directory .claude/hooks/files.", "delete the directory .claude/skills/new-ticket."}
	if out := p.run(1, "upgrade", append(left, settings+" is written")...); strings.Contains(out, "Wired") || strings.Contains(out, "Hooks of others") {
		t.Errorf("nothing is wired:\n%s", out)
	}
	if s := p.read(settings); strings.Contains(s, "# bahamas") || !strings.Contains(s, "echo own") {
		t.Errorf("wrong entries are left:\n%s", s)
	}
	p.checks(1, left...)
	p.run(1, "sync", left...)
	p.remove(".claude")
	p.checks(0)
	if p.state() != unwired {
		t.Errorf("something else is left:\n%s", p.state())
	}
}

// Without wiring, packages are not read, and what others have below .claude does not matter.
func TestNoWiring(t *testing.T) {
	p := newWired(t)
	p.change(packed+"wiring.toml", "format = 0", "format = 7")
	p.commit()
	p.stops("upgrade", packed+"wiring.toml:3: format must be 0")
	p.manifest(`targets = ["claude-md"]`, "")
	p.write(settings, "nope")
	p.mkdir(".git")
	for _, command := range []string{"upgrade", "sync", full, short} {
		if out := p.run(0, command); strings.Contains(out, ".claude") || strings.Contains(out, "signatures") {
			t.Errorf("%s says something about wiring:\n%s", command, out)
		}
	}
	p.remove(".claude")
	if err := os.WriteFile(p.path(".claude"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"upgrade", "sync", full, short} {
		p.run(0, command)
	}

	// The form without a manifest does not even look at the manifest.
	p.wire(p.key("files"))
	for _, command := range []string{"sync", "check"} {
		p.run(0, command+" --process "+p.source+"/process --binding "+p.source+"/bindings/files.toml --target claude-md")
	}

	// Entries of Bahamas that somebody has brought back are found.
	p.remove(".claude")
	p.manifest(`targets = ["claude-md"]`, "")
	p.write(settings, `{"hooks": {"SessionStart": [`+oldGroup+`]}}`)
	p.checks(1, settings+" does not have the current entries of bahamas")
	p.run(0, "sync", settings+" is written")
	p.checks(0)
}

// Each case is a commit of the source that cannot be used, also if a lock already names it.
func TestPackagesInTheSource(t *testing.T) {
	p := newWired(t)
	p.run(0, "upgrade")
	good := p.git("rev-parse", "HEAD")
	before := p.files()
	copyAdapter := func(name string) {
		if err := os.CopyFS(filepath.Join(p.source, "adapters", name), os.DirFS(filepath.Join(p.source, "adapters", "files"))); err != nil {
			t.Fatal(err)
		}
	}
	bind := func(name string) {
		p.change("bindings/files.toml", "[bind]\n", name+" = \"../adapters/"+name+"\"\n\n[bind]\n\"tracker.next\" = \""+name+"\"\n")
	}
	rename := func(name string) {
		p.change("adapters/"+name+"/adapter.toml", `name = "files"`, `name = "`+name+`"`)
		p.change("adapters/"+name+"/claude-code/wiring.toml", `name = "files"`, `name = "`+name+`"`)
	}
	for name, c := range map[string]struct {
		change  func()
		signers string // besides files
		want    string
	}{
		"no signature": {func() { p.git("rm", "--quiet", packed+"package.sig") }, "", "package.sig of the package files is missing, so the package is not signed"},
		"changed after it was signed": {func() { p.change(packed+"hooks/open-tickets.sh", "tickets/", "elsewhere/") }, "",
			"package.sig of the package files does not fit the package"},
		"another key": {func() {
			signer := p.signer
			p.signer = sshsigtest.New()
			p.sign("files")
			p.signer = signer
		}, "", "package.sig of the package files is by the key "},
		"no package": {func() { p.git("rm", "--quiet", "-r", packed) }, "",
			"wiring in .bahamas.toml names claude-code, but no adapter that [bind] of the binding files names has a package for it"},
		"two with the same name": {func() { copyAdapter("more"); bind("more") }, "", "two packages have the name files"},
		"two with the same skill": {func() {
			copyAdapter("more")
			bind("more")
			rename("more")
			p.sign("more")
		}, "more", "the packages files and more both bring the skill new-ticket"},
		"one without a signer": {func() { copyAdapter("more"); bind("more"); rename("more") }, "", "signers.more is missing in .bahamas.toml"},
	} {
		t.Run(name, func(t *testing.T) {
			p.t = t
			p.git("checkout", "--quiet", "-B", "main", good)
			p.restore(before)
			c.change()
			bad := p.commit()
			if c.signers != "" {
				p.wire(p.key("files") + p.key(c.signers))
			}
			p.stops("upgrade", c.want)
			p.replace(p.path(".bahamas.lock"), good, bad)
			p.stops("sync", c.want)
			p.check(full, 2, c.want)
			if c.signers == "" {
				p.check(short, 0)
			}
		})
	}
	p.t = t
	p.git("checkout", "--quiet", "-B", "main", good)

	// Two adapters that do not get into each other's way. One is used under two names.
	copyAdapter("more")
	bind("more")
	p.change("bindings/files.toml", "[bind]\n", "again = \"../adapters/./more\"\n\n[bind]\n\"tracker.read\" = \"again\"\n")
	rename("more")
	p.git("add", "--all")
	p.git("mv", "adapters/more/claude-code/skills/new-ticket", "adapters/more/claude-code/skills/more")
	p.change("adapters/more/claude-code/wiring.toml", "skills/new-ticket", "skills/more")
	p.sign("more")
	// The package of an adapter that no row names is not read.
	copyAdapter("unused")
	p.change("adapters/unused/claude-code/wiring.toml", "format = 0", "format = 7")
	p.change("bindings/files.toml", "[adapters]\n", "[adapters]\nunused = \"../adapters/unused\"\n")
	p.commit()
	p.restore(before)
	p.wire(p.key("more") + p.key("files"))
	p.run(0, "upgrade", "the package files 0.1.0.", "the package more 0.1.0.", ".claude/hooks/more/open-tickets.sh is written", ".claude/skills/more/SKILL.md is written")
	p.run(0, "sync")
	p.checks(0, "the package files 0.1.0.", "the package more 0.1.0.")

	// One of them goes again.
	p.git("checkout", "--quiet", "-B", "main", good)
	p.commit()
	p.wire(p.key("files"))
	left := []string{"delete the directory .claude/hooks/more.", "delete the directory .claude/skills/more."}
	p.run(1, "upgrade", append(left, settings+" is written")...)
	p.checks(1, left...)
	if strings.Contains(p.read(settings), "/more/") {
		t.Errorf("the entry has not gone:\n%s", p.read(settings))
	}
}

func TestNewVersionOfAPackage(t *testing.T) {
	p := newWired(t)
	p.write(settings, `{"model": "x", "hooks": {"SessionStart": [`+ownGroup+`, `+ownGroup+`],
"Stop": [{"hooks": [{"type": "command", "command": "a\nTo do by hand: b"}, {"type": "prompt", "prompt": "c"}]}]}, "z": 1.0}`)
	list := []string{
		"Hooks of others in .claude/settings.json, which bahamas does not judge:\n",
		"\n  \"SessionStart\" for \"Bash\": \"echo own\"\n", "\n  \"Stop\": \"a\\nTo do by hand: b\"\n", "\n  \"Stop\": \"type prompt\"\n",
	}
	p.run(0, "upgrade", append(list, "  each machine needs: The command grep.\n", "  hook: SessionStart runs hooks/open-tickets.sh\n", "  skill: new-ticket\n")...)
	p.checks(0, "Hooks of others in .claude/settings.json, which bahamas does not judge: 4.")
	first := p.read(settings)
	_, rest, _ := strings.Cut(first, `"Stop"`)
	if !strings.HasPrefix(first, "{\n  \"model\": \"x\",\n  \"hooks\": {\n    \"SessionStart\": [\n      {\n        \"matcher\": \"Bash\"") ||
		!strings.Contains(rest, `"command": "a\nTo do by hand: b"`) || !strings.HasSuffix(rest, "\n  \"z\": 1.0\n}\n") {
		t.Errorf("the entries of others have changed:\n%s", first)
	}

	set := func(from, to string) {
		t.Helper()
		p.change(packed+"wiring.toml", `version = "`+from+`"`, `version = "`+to+`"`)
		p.sign("files")
		p.commit()
	}
	p.change(packed+"wiring.toml", "timeout = 5", "timeout = 7")
	set("0.1.0", "0.10.0")
	if out := p.run(0, "upgrade", "the package files 0.10.0", settings+" is written", hooksDir+"wiring.toml is written"); strings.Contains(out, "older") {
		t.Errorf("0.10.0 is not older:\n%s", out)
	}
	if got, want := p.read(settings), strings.Replace(first, `"timeout": 5`, `"timeout": 7`, 1); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	set("0.10.0", "0.9.0")
	p.run(0, "upgrade", "The package files is older than before: 0.9.0 instead of 0.10.0.")

	// A skill and a file go. A line that looks compiled does not make a file of a package a leftover.
	p.git("mv", packed+"skills/new-ticket", packed+"skills/ticket")
	p.git("mv", packed+"hooks/open-tickets.sh", packed+"hooks/tickets.sh")
	p.change(packed+"wiring.toml", "skills/new-ticket", "skills/ticket")
	p.change(packed+"wiring.toml", "hooks/open-tickets.sh", "hooks/tickets.sh")
	p.change(packed+"wiring.toml", `run = "hooks/open-tickets.sh"`, `run = "hooks/tickets.sh"`)
	p.change(packed+"skills/ticket/SKILL.md", "\n# ", "\n<!-- Compiled by bahamas: x -->\n\n# ")
	set("0.9.0", "0.11.0")
	left := []string{"delete the directory .claude/skills/new-ticket.", "delete or move " + script + "."}
	p.run(1, "upgrade", left...)
	p.checks(1, left...)
	p.remove(".claude/skills/new-ticket")
	p.remove(script)
	p.checks(0)
	p.run(0, "sync")

	// A new major version of the process stops before anything is written.
	version, _, _ := strings.Cut(strings.SplitN(p.read(".bahamas.lock"), "version = \"", 2)[1], `"`)
	p.change("process/process.toml", `version = "`+version+`"`, `version = "9.0.0"`)
	set("0.11.0", "0.12.0")
	state := p.state()
	p.run(1, "upgrade", "nothing was written")
	if p.state() != state {
		t.Error("something was written")
	}
	p.run(0, "upgrade --major", "the package files 0.12.0")
}

// A real repository of Git: what it ignores, and how a checkout on Windows looks.
func TestWiringInARepositoryOfGit(t *testing.T) {
	p := newWired(t)
	git := func(dir string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	git(p.root, "init", "--quiet")
	const ignored = "make git accept these files"
	edit(t, p.path(".gitignore"), to(ignoreLines+".claude/settings.json\n.claude/skills/new-ticket/\n"))
	p.run(1, "upgrade", ignored, "\n\n"+skillDir+".gitattributes\n"+skillDir+"SKILL.md\n"+settings+"\n")
	p.run(1, "sync", ignored)
	for _, command := range []string{full, short} {
		if out := p.check(command, 0); strings.Contains(out, ignored) {
			t.Errorf("%s asks git:\n%s", command, out)
		}
	}
	// What is in the repository already is not ignored.
	git(p.root, "add", "--force", ".")
	p.run(0, "sync")
	edit(t, p.path(".gitignore"), to(ignoreLines))
	git(p.root, "add", ".")
	git(p.root, "commit", "--quiet", "--message=test")

	clone := filepath.Join(t.TempDir(), "clone")
	git(p.root, "-c", "core.autocrlf=true", "clone", "--quiet", "--config", "core.autocrlf=true", ".", clone)
	q := *p.fixture
	q.root = clone
	if !strings.Contains(q.read(settings), "\r\n") || !strings.Contains(q.read(".gitignore"), "\r\n") || strings.Contains(q.read(script), "\r") {
		t.Fatal("the clone does not look like one on Windows")
	}
	q.checks(0)
	state := q.state()
	q.run(0, "sync")
	q.run(0, "upgrade")
	if q.state() != state {
		t.Error("the line ends of a checkout were changed")
	}

	// git cannot answer.
	edit(t, filepath.Join(clone, ".git", "index"), to("damaged"))
	q.replace(q.path(settings), `"timeout": 5`, `"timeout": 6`)
	q.stops("sync", "git check-ignore")
	q.stops("upgrade", "git check-ignore")
}

// Git hides what the line for a pattern is for, and nothing else.
func TestLineForAPatternInGit(t *testing.T) {
	p := newWired(t)
	edit(t, p.path(".gitignore"), to("/.files/cache\n"))
	out := p.run(1, "upgrade")
	_, rest, found := strings.Cut(out, "nobody may commit them:\n\n")
	line, _, _ := strings.Cut(rest, "\n")
	if !found {
		t.Fatalf("upgrade does not ask for a line:\n%s", out)
	}
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", p.root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	git("init", "--quiet")
	hidden := []string{".files/.cache-.tmp", ".files/.cache-k3x9q2.tmp"}
	shown := []string{".files/.cache-k3x9q2.md", ".files/other.tmp", ".files/sub/.cache-a.tmp", "sub/.files/.cache-a.tmp", ".cache-a.tmp"}
	for _, name := range append(hidden, shown...) {
		p.write(name, "")
	}
	for _, line := range []string{line, strings.TrimPrefix(line, "/")} {
		edit(t, p.path(".gitignore"), to("/.files/cache\n"+line+"\n"))
		p.checks(0)
		untracked := strings.Split(git("status", "--porcelain", "--untracked-files=all"), "\n")
		for _, name := range hidden {
			if slices.Contains(untracked, "?? "+name) {
				t.Errorf("with the line %s, git offers %s for a commit", line, name)
			}
		}
		for _, name := range shown {
			if !slices.Contains(untracked, "?? "+name) {
				t.Errorf("with the line %s, git hides %s", line, name)
			}
		}
	}
}

// The lock is prepared last, after all files of the package. In the end nothing has changed.
func TestFailedWriteKeepsTheWiring(t *testing.T) {
	p := newWired(t)
	p.run(0, "upgrade")
	p.change(packed+"hooks/open-tickets.sh", "tickets/", "elsewhere/")
	p.change(packed+"wiring.toml", "timeout = 5", "timeout = 6")
	p.sign("files")
	p.commit()
	if err := os.Chmod(p.root, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(p.root, 0o755)
	if f, err := os.Create(p.path("x")); err == nil {
		f.Close()
		t.Skip("a directory cannot be protected here")
	}
	p.stops("upgrade", "permission denied")
	os.Chmod(p.root, 0o755)
	p.checks(0)
	p.run(0, "upgrade", script+" is written", settings+" is written", ".bahamas.lock is written")
}

func TestHasLine(t *testing.T) {
	for text, want := range map[string]bool{
		"a/b": true, "/a/b": true, "x\n/a/b\ny": true, "x\r\na/b\r\n": true, "\ufeffa/b\n": true, "a/b  \n": true,
		"": false, "# a/b": false, "!a/b": false, " a/b": false, "a/b/": false, "a/": false, "//a/b": false, "a/b\t": false, "A/b": false, "xa/b": false,
	} {
		if hasLine(text, "a/b") != want {
			t.Errorf("%q: got %v", text, !want)
		}
	}
}
