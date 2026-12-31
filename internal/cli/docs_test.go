package cli

import (
	"os"
	"os/exec"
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
	keyPrint = regexp.MustCompile(`SHA256:(…|[0-9A-Za-z+/]{43})`)
	word     = regexp.MustCompile(`"[^"]*"|\S+`)
	exitCode = regexp.MustCompile("(?s)^.*?exit code is ([0-9])")
)

// signer is a throwaway key. It stands in for the one of the reader.
type signer struct{ program, private, public string }

func newSigner(t *testing.T, program string) signer {
	t.Helper()
	k := signer{program: program, private: filepath.Join(t.TempDir(), "key")}
	// ssh-keygen would ask an agent for the key. The keys there are none of this test's business.
	t.Setenv("SSH_AUTH_SOCK", "")
	if out, err := exec.Command(program, "-q", "-t", "ed25519", "-N", "", "-C", "test", "-f", k.private).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	public, err := os.ReadFile(k.private + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	k.public = strings.TrimSpace(string(public))
	return k
}

// words splits a command as a shell does, as far as the guides need it, and puts the key in.
func (k signer) words(line string) []string {
	words := word.FindAllString(line, -1)
	for i, w := range words {
		switch w = strings.Trim(w, `"`); w {
		case "$KEY":
			w = k.private
		case "ssh-ed25519 AAAA…":
			w = k.public
		}
		words[i] = w
	}
	return words
}

// script runs the lines of a block that prints nothing the guide shows. Each has to succeed.
func (k signer) script(t *testing.T, body string) {
	t.Helper()
	for line := range strings.Lines(body) {
		words := k.words(line)
		n := len(words)
		switch {
		case words[0] == "bahamas" && n > 3 && words[n-2] == ">":
			code, stdout, stderr := run(words[1 : n-2]...)
			if code != 0 {
				t.Fatalf("%sexit code %d\n%s%s", line, code, stdout, stderr)
			}
			edit(t, words[n-1], to(stdout))
		case words[0] == "ssh-keygen" && k.program != "":
			if out, err := exec.Command(k.program, words[1:]...).CombinedOutput(); err != nil {
				t.Fatalf("%s%v\n%s", line, err, out)
			}
		case words[0] == "mv" && n == 3:
			if err := os.Rename(words[1], filepath.FromSlash(words[2])); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatalf("this test cannot run: %s", line)
		}
	}
}

// guide does what a guide tells its reader. A block after a line such as "`process/process.md`:" is
// written to that file. A bash block that starts with bahamas is run; the text block after it is
// what it prints, and the text up to the next block says its exit code. If such a block has several
// lines, it is a script. Other blocks are for the reader. The guide has to have this many files and
// commands, so that none is overlooked; a script counts as one.
func guide(t *testing.T, text string, key signer, files, commands int) {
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
		case language == "bash" && strings.HasPrefix(body, "bahamas ") && strings.Count(body, "\n") > 1:
			key.script(t, body)
			commands--
		case language == "bash" && strings.HasPrefix(body, "bahamas "):
			var stdout, stderr string
			code, stdout, stderr = run(key.words(body)[1:]...)
			printed, pending = stdout+stderr, body
			commands--
		case language == "text":
			if pending == "" {
				t.Fatalf("no command prints this:\n%s", body)
			}
			hide := func(s string) string {
				return keyPrint.ReplaceAllString(commitID.ReplaceAllString(s, "commit"), "SHA256")
			}
			if hide(printed) != hide(body) {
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
	shared, existing, ok := strings.Cut(shared, "\n## 7. ")
	if !ok {
		t.Fatal("the guide has no step 7")
	}
	guide(t, start, signer{}, 4, 2)

	// In step 6 the process gets a repository of its own. git finds it on the server of this test.
	shares := newSource(t, ".")
	config := os.Getenv("GIT_CONFIG_GLOBAL")
	edit(t, config, func(s string) string {
		return s + "[url \"" + shares.server.URL + "/source\"]\n	insteadOf = https://github.com/example/process\n"
	})
	adapter, signed, ok := strings.Cut(adapter, "\n## 5. ")
	if !ok {
		t.Fatal("the guide has no step 5")
	}
	guide(t, shared, signer{}, 1, 3)
	first, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	lantern := t.TempDir()
	shares.git("init", "--quiet", "--initial-branch=main", lantern)
	shares.git("-C", lantern, "remote", "add", "origin", "https://github.com/example/lantern")
	shares.git("-C", lantern, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	t.Chdir(lantern)
	guide(t, existing, signer{}, 2, 2)
	t.Chdir(first)
	guide(t, adapter, signer{}, 3, 3)

	// Step 9 says how the new adapter gets into the repository of the process.
	if code, _, _ := run("check"); code != 1 {
		t.Errorf("check with the old lock: exit code %d", code)
	}
	share := func() {
		t.Helper()
		target := filepath.Join(shares.source, "adapters")
		if err := os.RemoveAll(target); err != nil { // CopyFS does not overwrite
			t.Fatal(err)
		}
		if err := os.CopyFS(target, os.DirFS("adapters")); err != nil {
			t.Fatal(err)
		}
	}
	share()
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

	// Step 5 of the second guide: a package, and a repository that uses it.
	program, err := exec.LookPath("ssh-keygen")
	if err != nil && os.Getenv("CI") != "" {
		t.Fatal("CI has to test the package of the guide, and there is no ssh-keygen: ", err)
	} else if err != nil {
		t.Skip("there is no ssh-keygen here, so the package of the guide is not signed and not tested")
	}
	key := newSigner(t, program)
	guide(t, signed, key, 2, 4)
	share()
	shares.commit()
	wiring := ""
	for _, block := range fence.FindAllStringSubmatch(signed, -1) {
		if strings.Contains(block[2], "[signers]") {
			wiring = strings.ReplaceAll(block[2], "ssh-ed25519 AAAA…", key.public)
		}
	}
	shares.replace(".bahamas.toml", "[source]", wiring+"\n[source]")
	code, stdout, stderr := run("upgrade")
	if code != 0 || !strings.Contains(stdout, "each machine needs: The command beacon") {
		t.Errorf("upgrade with the package: %d\n%s%s", code, stdout, stderr)
	}
	if _, err := os.Stat(".claude/hooks/beacon/beacon-start.sh"); err != nil {
		t.Error(err)
	}
	if code, stdout, stderr := run("check"); code != 0 {
		t.Errorf("check with the package: %d\n%s%s", code, stdout, stderr)
	}
}
