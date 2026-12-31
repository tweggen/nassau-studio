package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/project"
)

const (
	security = `overlays = ["overlays/security"]`
	profiles = "\n[profiles.site]\nabout = \"It has a website.\"\ntags = [\"website\"]\n\n[profiles.library]\nabout = \"It is only a library.\"\n"

	fromSecurity = "- **A change to the handling of passwords**"
	fromSite     = "A change to the website needs a screenshot"
)

// The example compiles with both bindings, and only adds to what the process gives without it.
func TestExampleOverlay(t *testing.T) {
	for binding, want := range map[string][]string{
		"bare":  {"- Merge it only when the tests have passed (§3): `gh pr checks", "\n## 6. Security reports\n", "(§5)."},
		"files": {"\n## 5. Security reports\n", "(§4)."},
	} {
		dir := t.TempDir()
		args := example("sync", binding, dir, "--target", "claude-md", "--outputs-only")
		if code, _, stderr := run(args...); code != 0 {
			t.Fatal(stderr)
		}
		without, _ := os.ReadFile(filepath.Join(dir, lighthouse))
		if code, _, stderr := run(append(args, "--overlay", examples+"overlays/security")...); code != 0 || stderr != "" {
			t.Fatalf("%s: exit code %d\n%s", binding, code, stderr)
		}
		data, _ := os.ReadFile(filepath.Join(dir, lighthouse))
		with := string(data)
		for _, s := range append(want, "after 2 days", fromSecurity) {
			if !strings.Contains(with, s) {
				t.Errorf("%s: no %q in\n%s", binding, s, with)
			}
		}
		for line := range strings.Lines(strings.Replace(string(without), "after 3 days", "after 2 days", 1)) {
			if line == "\n" {
				continue
			}
			_, after, ok := strings.Cut(with, line)
			if !ok {
				t.Fatalf("%s: this line is missing or in another place: %s", binding, line)
			}
			with = after
		}
	}
}

func TestProfileWithoutManifest(t *testing.T) {
	dir := t.TempDir()
	process := filepath.Join(dir, "process")
	if err := os.CopyFS(process, os.DirFS(examples+"process")); err != nil {
		t.Fatal(err)
	}
	edit(t, filepath.Join(process, "process.toml"), func(s string) string { return s + profiles })
	args := []string{"--process", process, "--binding", examples + "bindings/bare.toml", "--target", "claude-md", "--out", dir, "--outputs-only"}
	for _, command := range []string{"sync", "check"} {
		code, _, stderr := run(append([]string{command}, args...)...)
		if code != 2 || !strings.Contains(stderr, "has profiles, and none is chosen") || !strings.Contains(stderr, "\n  library: It is only a library.\n  site: It has a website.\n") {
			t.Errorf("%s without a profile: %d, %s", command, code, stderr)
		}
	}
	for _, tt := range []struct {
		args          []string
		site, english bool // which tags apply
	}{
		{[]string{"--profile", "library"}, false, true},
		{[]string{"--profile", "site"}, true, true},
		{[]string{"--profile", "library", "--tags", "translations"}, false, false},
	} {
		if code, _, stderr := run(append(append([]string{"sync"}, args...), tt.args...)...); code != 0 {
			t.Fatal(stderr)
		}
		data, _ := os.ReadFile(filepath.Join(dir, lighthouse))
		if strings.Contains(string(data), fromSite) != tt.site || strings.Contains(string(data), "Translations") == tt.english {
			t.Errorf("%v: wrong tags:\n%s", tt.args, data)
		}
	}
}

func TestOverlaysWithManifest(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	before := p.read(lighthouse)

	// An overlay is chosen: only upgrade takes it.
	p.replace(p.path(".bahamas.toml"), "\nbinding", "\n"+security+"\nbinding")
	p.stops("sync", "[source] in .bahamas.toml is not the one in .bahamas.lock; run bahamas upgrade")
	p.run(1, "check", "[source] in .bahamas.toml is not the one")
	p.run(1, "check --digests-only", "[source] in .bahamas.toml is not the one")
	p.run(0, "upgrade", "The overlay overlays/security is new here.\n", lighthouse+" is written", ".bahamas.lock is written")
	if !strings.Contains(p.read(lighthouse), fromSecurity) {
		t.Error("the text of the overlay is missing")
	}
	manifest, text := digestOf(t, filepath.Join(p.source, "overlays/security/overlay.toml")), digestOf(t, filepath.Join(p.source, "overlays/security/security.md"))
	digest := project.Digest([]byte(manifest + "  overlay.toml\n" + text + "  security.md\n"))
	lock := p.read(".bahamas.lock")
	if want := "\n[overlays]\n\"overlays/security\" = \"" + digest + "\"\n"; !strings.Contains(lock, want) || !strings.Contains(lock, "\n"+security+"\n") {
		t.Errorf("the lock has no %s:\n%s", want, lock)
	}
	state := p.state()
	if out := p.run(0, "upgrade", "is the newest"); strings.Contains(out, "overlay") {
		t.Errorf("no overlay changed:\n%s", out)
	}
	p.run(0, "sync", lighthouse+" is current")
	p.run(0, "check", lighthouse+" is current")
	p.run(0, "check --digests-only", lighthouse+" is current")
	if p.state() != state {
		t.Error("a second run changed something")
	}

	// Another digest: sync and check stop, and --digests-only believes it.
	edit(t, p.path(".bahamas.lock"), to(strings.Replace(lock, digest, strings.Repeat("0", 64), 1)))
	p.stops("sync", "do not have the digests in .bahamas.lock: overlays.")
	p.run(2, "check", "do not have the digests in .bahamas.lock: overlays.")
	p.run(0, "check --digests-only")
	edit(t, p.path(".bahamas.lock"), to(lock))

	// The overlay changes in the source.
	p.change("overlays/security/security.md", "in person", "by phone")
	p.commit()
	p.run(0, "sync", lighthouse+" is current")
	p.run(0, "upgrade", "From lighthouse ", "The overlay overlays/security has changed.\n", lighthouse+" is written")
	if !strings.Contains(p.read(lighthouse), "by phone") {
		t.Error("the new text did not arrive")
	}

	// It has a defect, belongs to another process, or is gone.
	p.change("overlays/security/security.md", "- Merge", "<!-- - Merge")
	p.commit()
	p.stops("upgrade", "in commit ", "overlays/security/security.md:4: an overlay cannot have HTML or a comment outside of code")
	p.change("overlays/security/overlay.toml", `"lighthouse"`, `"harbour"`)
	p.commit()
	p.stops("upgrade", `overlays/security/overlay.toml:5: process is "harbour", but the process is lighthouse`)
	p.git("rm", "--quiet", "-r", "overlays")
	p.commit()
	p.stops("upgrade", "overlays/security/overlay.toml: the file does not exist")

	// It is not chosen any more.
	p.replace(p.path(".bahamas.toml"), security+"\n", "")
	p.run(0, "upgrade", "The overlay overlays/security is not used any more.\n")
	if p.read(lighthouse) != before || strings.Contains(p.read(".bahamas.lock"), "overlays") {
		t.Errorf("something of the overlay is left:\n%s", p.read(".bahamas.lock"))
	}
}

func TestOverlayIsNoLink(t *testing.T) {
	p := newProject(t)
	target := filepath.Join(t.TempDir(), "target")
	link := func(leadsTo, name string) { // without a link on disk, which not every system has
		t.Helper()
		edit(t, target, to(leadsTo))
		p.git("update-index", "--add", "--cacheinfo", "120000,"+p.git("hash-object", "-w", target)+","+name)
	}
	if err := os.Mkdir(filepath.Join(p.source, "overlays/inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(p.source, "overlays/security/overlay.toml"))
	if err != nil {
		t.Fatal(err)
	}
	edit(t, filepath.Join(p.source, "overlays/inside/overlay.toml"), to(string(manifest)))
	p.commit()
	link("security", "overlays/linked")
	link("../security/security.md", "overlays/inside/security.md")
	p.git("commit", "--quiet", "--message=test")
	for _, name := range []string{"linked", "inside"} {
		p.manifest(`targets = ["claude-md"]`, "overlays = [\"overlays/"+name+"\"]\n")
		p.stops("upgrade", "is a symbolic link; a source cannot contain one")
	}
}

func TestOverlayWarning(t *testing.T) {
	p := newProject(t)
	p.change("overlays/security/security.md", "to=changes", "to=checks") // needs CI, which this binding does not have
	p.commit()
	p.manifest(`targets = ["claude-md"]`, security+"\n")
	p.run(0, "upgrade", "warning: overlays/security/security.md:1: this addition is left out with the section checks,")
	p.run(0, "check", "warning: overlays/security/security.md:1: this addition is left out with")
}

func TestProfilesWithManifest(t *testing.T) {
	const targets = `targets = ["claude-md"]`
	p := newProject(t)
	p.run(0, "upgrade")
	p.manifest(targets+"\nprofile = \"site\"", "")
	p.stops("sync", `the process lighthouse has no profiles, but the profile "site" is chosen`)
	p.run(2, "check", "has no profiles")
	p.manifest(targets, "")

	// The process gets profiles with a new major version.
	const list = "the process lighthouse has profiles, and none is chosen. Name one with profile in the manifest, or with --profile without a manifest:\n  library: It is only a library.\n  site: It has a website.\n"
	edit(t, filepath.Join(p.source, "process/process.toml"), func(s string) string {
		return strings.Replace(s, "version = \"1.", "version = \"2.", 1) + profiles
	})
	p.commit()
	state := p.state()
	p.run(1, "upgrade", "nothing was written", "For this version, .bahamas.toml has to change: "+list)
	if p.state() != state {
		t.Error("a new major version was written without --major")
	}
	p.stops("upgrade --major", list)
	p.manifest(targets+"\nprofile = \"nope\"", "")
	p.stops("upgrade --major", `has profiles, but not "nope"`, "\n  site: It has a website.")
	p.manifest(targets+"\nprofile = \"library\"", "")
	if out := p.run(1, "upgrade", "bahamas upgrade --major"); strings.Contains(out, "has to change") {
		t.Errorf("the manifest is right already:\n%s", out)
	}
	p.run(0, "upgrade --major")
	if strings.Contains(p.read(lighthouse), fromSite) || !strings.Contains(p.read(".bahamas.lock"), "\nprofile = \"library\"\n") {
		t.Errorf("wrong profile:\n%s", p.read(".bahamas.lock"))
	}

	// Without a profile, no command goes on.
	p.manifest(targets, "")
	p.stops("sync", list)
	p.run(2, "check", list)
	p.run(1, "check --digests-only", "profile in .bahamas.toml and in .bahamas.lock are not the same")

	// Another profile needs no new commit.
	locked := p.git("rev-parse", "HEAD")
	p.commit()
	p.manifest(targets+"\nprofile = \"site\"", "")
	p.run(1, "check", "profile in .bahamas.toml and in .bahamas.lock are not the same", fromSite)
	p.run(0, "sync", lighthouse+" is written", ".bahamas.lock is written")
	if !strings.Contains(p.read(lighthouse), fromSite) || !strings.Contains(p.read(".bahamas.lock"), locked) {
		t.Errorf("the profile did not arrive, or the commit changed:\n%s", p.read(".bahamas.lock"))
	}
	p.run(0, "check")

	// The tags of the manifest come on top.
	p.manifest(targets+"\nprofile = \"site\"\ntags = [\"translations\"]", "")
	p.run(0, "sync", lighthouse+" is written")
	if !strings.Contains(p.read(lighthouse), fromSite) || !strings.Contains(p.read(lighthouse), "The website in all languages") {
		t.Error("the tags of the profile and of the manifest do not both apply")
	}
}
