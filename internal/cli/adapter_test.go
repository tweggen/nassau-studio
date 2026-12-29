package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/sshsig"
	"go.nassau-records.de/bahamas/internal/sshsig/sshsigtest"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/wiring"
)

// copyExamples returns a copy of the examples and in it the package of the example adapter.
func copyExamples(t *testing.T) (dir, pack string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(examples)); err != nil {
		t.Fatal(err)
	}
	return dir, filepath.Join(dir, "adapters", "files", "claude-code")
}

// A defect in a package is the result of adapter check, and an error for adapter digest.
func TestDefectivePackage(t *testing.T) {
	dir, pack := copyExamples(t)
	ref := filepath.Join(dir, "adapters", "files")
	try := func(defects int, want ...string) {
		t.Helper()
		code, checked, stderr := run("adapter", "check", ref)
		if code != 1 || stderr != "" {
			t.Errorf("check: exit code %d\n%s%s", code, checked, stderr)
		}
		if n := strings.Count(checked, "\n") - 1; n != defects {
			t.Errorf("check finds %d defects, want %d:\n%s", n, defects, checked)
		}
		code, stdout, digested := run("adapter", "digest", ref)
		if code != 2 || stdout != "" {
			t.Errorf("digest: exit code %d\n%s%s", code, stdout, digested)
		}
		for _, w := range want {
			if !strings.Contains(checked, w) || !strings.Contains(digested, w) {
				t.Errorf("no %q in\n%s%s", w, checked, digested)
			}
		}
	}
	edit(t, filepath.Join(pack, "hooks", "open-tickets.sh"), func(s string) string { return s + "\r\n" })
	try(1, "files/claude-code/hooks/open-tickets.sh:9: contains a carriage return")
	edit(t, filepath.Join(pack, "wiring.toml"), func(s string) string { return strings.Replace(s, `"files"`, `"other"`, 1) })
	try(2, "files/claude-code/wiring.toml:4: name must be the name in adapter.toml")
	// Without the name of the adapter, that of the package cannot be compared with it.
	edit(t, filepath.Join(ref, "adapter.toml"), func(s string) string { return strings.Replace(s, `"files"`, `"Files"`, 1) })
	try(2, "files/adapter.toml:6: name must be", "open-tickets.sh:9: contains a carriage return")
}

func TestSignatureIsNotVerified(t *testing.T) {
	dir, pack := copyExamples(t)
	ref := filepath.Join(dir, "adapters", "files")
	_, before, _ := run("adapter", "digest", ref)
	edit(t, filepath.Join(pack, "package.sig"), to("no signature"))
	if code, stdout, _ := run("adapter", "check", ref); code != 0 || !strings.Contains(stdout, "package.sig is there, but not verified. To verify it, name the key with --signer.") {
		t.Errorf("exit code %d\n%s", code, stdout)
	}
	if _, after, _ := run("adapter", "digest", ref); after != before || before == "" {
		t.Errorf("the signature changes the text to sign:\n%s\n%s", before, after)
	}
}

// Each case changes the example adapter after its package was signed.
func TestSigner(t *testing.T) {
	signer, other := sshsigtest.New(), sshsigtest.New()
	key, err := sshsig.ParseKey(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	const (
		sig        = "files/claude-code/package.sig: "
		doesNotFit = sig + "does not fit the package: a file, the name, the version or the harness"
	)
	replace := func(name, old, new string) func(*testing.T, string) {
		return func(t *testing.T, ref string) {
			edit(t, filepath.Join(ref, filepath.FromSlash(name)), func(s string) string {
				if !strings.Contains(s, old) {
					t.Fatalf("%s does not contain %q", name, old)
				}
				return strings.Replace(s, old, new, 1)
			})
		}
	}
	const sigFile, wiringFile = "claude-code/package.sig", "claude-code/wiring.toml"
	for _, tt := range []struct {
		name   string
		change func(t *testing.T, ref string)
		want   []string // the defects; none if the adapter is valid
	}{
		{"unchanged", func(*testing.T, string) {}, nil},
		{"changed adapter.toml", replace("adapter.toml", `version = "0.1.0"`, `version = "0.1.1"`), nil},
		{"not signed", func(t *testing.T, ref string) {
			if err := os.Remove(filepath.Join(ref, filepath.FromSlash(sigFile))); err != nil {
				t.Fatal(err)
			}
		}, []string{sig + "is missing, so the package is not signed"}},
		{"empty signature", func(t *testing.T, ref string) {
			edit(t, filepath.Join(ref, filepath.FromSlash(sigFile)), to(""))
		}, []string{sig + "is not an SSH signature"}},
		{"another key", func(t *testing.T, ref string) {
			_, text, _ := run("adapter", "digest", ref)
			edit(t, filepath.Join(ref, filepath.FromSlash(sigFile)), to(string(other.Sign("bahamas-package", text))))
		}, []string{"and not by the expected " + key.Fingerprint()}},
		{"another namespace", func(t *testing.T, ref string) {
			_, text, _ := run("adapter", "digest", ref)
			edit(t, filepath.Join(ref, filepath.FromSlash(sigFile)), to(string(signer.Sign("bahamas-release", text))))
		}, []string{sig + `is for the namespace "bahamas-release", and not for "bahamas-package"`}},
		{"changed file", replace("claude-code/hooks/open-tickets.sh", "\n", "\n# more\n"), []string{doesNotFit}},
		{"changed version", replace(wiringFile, `version = "0.1.0"`, `version = "0.1.1"`), []string{doesNotFit}},
		{"taken over by another adapter", func(t *testing.T, ref string) {
			replace("adapter.toml", `name = "files"`, `name = "other"`)(t, ref)
			replace(wiringFile, `name = "files"`, `name = "other"`)(t, ref)
		}, []string{doesNotFit}},
		{"in the directory of another adapter", replace("adapter.toml", `name = "files"`, `name = "other"`),
			[]string{"files/claude-code/wiring.toml:4: name must be the name in adapter.toml"}},
		// The signature does not fit either, but this package is not verified.
		{"file and carriage return", replace("claude-code/hooks/open-tickets.sh", "\n", "\r\n"),
			[]string{"open-tickets.sh:1: contains a carriage return"}},
		{"another defect in adapter.toml", func(t *testing.T, ref string) {
			replace("adapter.toml", `name = "files"`, `name = "Files"`)(t, ref)
			replace(wiringFile, `version = "0.1.0"`, `version = "0.1.1"`)(t, ref)
		}, []string{"files/adapter.toml:6: name must be", doesNotFit}},
		{"another defect beside the package", func(t *testing.T, ref string) {
			if err := os.Mkdir(filepath.Join(ref, "other"), 0o755); err != nil {
				t.Fatal(err)
			}
			edit(t, filepath.Join(ref, "other", "wiring.toml"), to(""))
			replace(wiringFile, `version = "0.1.0"`, `version = "0.1.1"`)(t, ref)
		}, []string{"files/other: has a wiring.toml", doesNotFit}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir, pack := copyExamples(t)
			ref := filepath.Join(dir, "adapters", "files")
			_, text, _ := run("adapter", "digest", ref)
			edit(t, filepath.Join(pack, "package.sig"), to(string(signer.Sign("bahamas-package", text))))
			tt.change(t, ref)
			code, stdout, stderr := run("adapter", "check", ref, "--signer", signer.PublicKey())
			if stderr != "" {
				t.Errorf("stderr is %s", stderr)
			}
			valid := "package.sig is a valid signature by the key " + key.Fingerprint() + ".\n"
			if tt.want == nil {
				if code != 0 || !strings.Contains(stdout, valid) || strings.Contains(stdout, "not verified") {
					t.Errorf("exit code %d\n%s", code, stdout)
				}
				return
			}
			if n := strings.Count(stdout, "\n") - 1; code != 1 || n != len(tt.want) || strings.Contains(stdout, "valid signature") {
				t.Errorf("exit code %d, %d defects, want %d\n%s", code, n, len(tt.want), stdout)
			}
			for _, w := range tt.want {
				if !strings.Contains(stdout, w) {
					t.Errorf("no %q in\n%s", w, stdout)
				}
			}
		})
	}
}

// Whatever keeps the signature from being verified is an error, so that CI cannot be green by mistake.
func TestSignerArguments(t *testing.T) {
	dir, pack := copyExamples(t)
	ref, signer := filepath.Join(dir, "adapters", "files"), sshsigtest.New()
	key := signer.PublicKey()
	_, text, _ := run("adapter", "digest", ref)
	edit(t, filepath.Join(pack, "package.sig"), to(string(signer.Sign("bahamas-package", text))))
	bare := filepath.Join(dir, "bare")
	if err := os.CopyFS(bare, os.DirFS(ref)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(bare, "claude-code")); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken")
	if err := os.CopyFS(broken, os.DirFS("testdata/broken")); err != nil {
		t.Fatal(err)
	}
	const secret = "c2VjcmV0"
	for _, tt := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"directory first", []string{ref, "--signer", key}, 0, "is a valid signature"},
		{"signer first", []string{"--signer", key, ref}, 0, "is a valid signature"},
		{"with =", []string{ref, "--signer=" + key}, 0, "is a valid signature"},
		{"no package", []string{bare, "--signer", key}, 2, "has no package, so there is no signature to verify"},
		{"no package, but defects", []string{broken, "--signer", key}, 1, "Defects: 3."},
		{"built-in", []string{"builtin:git", "--signer", key}, 2, "builtin:git has no package, so there is no signature to verify"},
		{"empty key", []string{ref, "--signer", ""}, 2, "--signer: this is not a public key"},
		{"no key", []string{ref, "--signer"}, 2, "flag needs an argument"},
		{"name of a file", []string{ref, "--signer", secret + "/key.pub"}, 2, "--signer: this is not a public key; give the key itself and not the name of its file"},
		{"private key", []string{ref, "--signer", "-----BEGIN OPENSSH PRIVATE KEY-----\n" + secret}, 2, "bahamas: this is a private key"},
		{"key without quotes", append([]string{ref, "--signer"}, strings.Fields(key)...), 2, `write it as: bahamas adapter check DIR [--signer "KEY"]`},
		{"two keys", []string{ref, "--signer", key, "--signer", key}, 2, "--signer: it is given twice"},
		{"two keys, the first is none", []string{ref, "--signer", secret, "--signer", key}, 2, "--signer: it is given twice"},
		{"two directories", []string{ref, bare, "--signer", key}, 2, "write it as: bahamas adapter check DIR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := run(append([]string{"adapter", "check"}, tt.args...)...)
			if code != tt.code || (code == 2) != (stdout == "") || (code == 2) != (stderr != "") {
				t.Errorf("exit code %d, want %d\n%s%s", code, tt.code, stdout, stderr)
			}
			if out := stdout + stderr; !strings.Contains(out, tt.want) || strings.Contains(out, secret) || strings.Contains(out, key) {
				t.Errorf("no %q, or a value that should not be there, in\n%s", tt.want, out)
			}
		})
	}
}

// A private key in any place must not end up in the log of a CI run.
func TestPrivateKeyIsNotRepeated(t *testing.T) {
	const secret = "c2VjcmV0"
	const private = "-----BEGIN OPENSSH PRIVATE KEY-----\n" + secret + "\n-----END OPENSSH PRIVATE KEY-----"
	for _, args := range [][]string{
		{"check", private},
		{"check", "dir", private},
		{"check", "dir", "--signer=" + private},
		{"digest", private},
		{"digest", "dir", "--harness", private},
		{private},
	} {
		code, stdout, stderr := run(append([]string{"adapter"}, args...)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "this is a private key") || strings.Contains(stderr, secret) {
			t.Errorf("%q: exit code %d\n%s%s", args, code, stdout, stderr)
		}
	}
}

func TestNoPackage(t *testing.T) {
	dir, pack := copyExamples(t)
	if err := os.RemoveAll(pack); err != nil {
		t.Fatal(err)
	}
	ref := filepath.Join(dir, "adapters", "files")
	if code, stdout, _ := run("adapter", "check", ref); code != 0 || strings.Contains(stdout, "package") {
		t.Errorf("exit code %d\n%s", code, stdout)
	}
	if code, stdout, stderr := run("adapter", "digest", ref, "--harness", "claude-code"); code != 2 || stdout != "" || !strings.Contains(stderr, "has no package") {
		t.Errorf("exit code %d\n%s%s", code, stdout, stderr)
	}
}

// There is only one harness so far, so no adapter on disk can have two packages.
func TestChoosePackage(t *testing.T) {
	a, b := &wiring.Package{Harness: "a"}, &wiring.Package{Harness: "b"}
	for _, tt := range []struct {
		packages []*wiring.Package
		harness  string
		want     *wiring.Package
		err      string
	}{
		{nil, "", nil, "has no package"},
		{nil, "a", nil, "has no package"},
		{[]*wiring.Package{a}, "", a, ""},
		{[]*wiring.Package{a}, "a", a, ""},
		{[]*wiring.Package{a}, "b", nil, "has no package for b; there are a"},
		{[]*wiring.Package{a, b}, "", nil, "choose one with --harness: a, b"},
		{[]*wiring.Package{a, b}, "b", b, ""},
	} {
		got, err := choosePackage(tt.packages, tt.harness)
		if got != tt.want || (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
			t.Errorf("%d packages, %q: got %v, %v", len(tt.packages), tt.harness, got, err)
		}
	}
}

// Without wiring in the manifest, a package is not read, so a defective one changes nothing.
func TestCompileIgnoresPackages(t *testing.T) {
	dir, pack := copyExamples(t)
	edit(t, filepath.Join(pack, "wiring.toml"), to("no package"))
	args := []string{"check", "--process", filepath.Join(dir, "process"), "--binding", filepath.Join(dir, "bindings", "files.toml"),
		"--out", filepath.Join(dir, "output", "files"), "--tags", "website,translations", "--outputs-only"}
	for _, name := range target.Names {
		args = append(args, "--target", name)
	}
	if code, stdout, stderr := run(args...); code != 0 || stderr != "" {
		t.Errorf("exit code %d\n%s%s", code, stdout, stderr)
	}

	p := newProject(t)
	p.run(0, "upgrade")
	lock := p.read(".bahamas.lock")
	p.change("adapters/files/claude-code/wiring.toml", "format = 0", "format = 7")
	p.commit()
	p.run(0, "upgrade")
	p.run(0, "sync")
	p.run(0, "check")
	if got := withoutCommit(p.read(".bahamas.lock")); got != withoutCommit(lock) || strings.Contains(got, "claude-code") {
		t.Errorf("the lock was\n%s\nand is\n%s", lock, got)
	}
}

func withoutCommit(lock string) string {
	var lines []string
	for line := range strings.Lines(lock) {
		if !strings.HasPrefix(line, "commit = ") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}
