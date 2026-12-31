package project

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.nassau-records.de/bahamas/internal/sshsig"
)

const manifest = `format = 0
targets = ["cursor-rules", "claude-md"]
tags = ["b", "a"]

[source]
git = "https://example.com/process.git"
ref = "main"
process = "process"
binding = "bindings/house.toml"

[params.github]
repo = "example/\"quoted\" ü"
`

func readManifest(t *testing.T, text string) (*Manifest, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ManifestName), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return ReadManifest(dir)
}

func TestReadManifest(t *testing.T) {
	s, err := readManifest(t, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(append(s.Targets, s.Tags...), " "); got != "claude-md cursor-rules a b" {
		t.Errorf("targets and tags: %s", got)
	}
	if got := s.Overrides()["github.repo"]; got != `example/"quoted" ü` {
		t.Errorf("github.repo is %s", got)
	}
	for _, change := range [][2]string{
		{"tags = [\"b\", \"a\"]\n", ""},
		{`"https://example.com/process.git"`, `"ssh://git@example.com/process.git"`},
		{`ref = "main"`, `ref = "v1.0"`},
		{`process = "process"`, `process = "."`},
		{`binding = "bindings/house.toml"`, `binding = "house.toml"`},
		{"[params.github]\nrepo = \"example/\\\"quoted\\\" ü\"\n", ""},
	} {
		if _, err := readManifest(t, replaced(t, manifest, change)); err != nil {
			t.Errorf("%s: %v", change[1], err)
		}
	}
	if s, err := ReadManifest(t.TempDir()); s != nil || err != nil {
		t.Errorf("without a file: %v, %v", s, err)
	}
}

// What NewManifest writes is read as what it was given.
func TestNewManifest(t *testing.T) {
	for _, text := range []string{manifest, overlaid} {
		want, err := readManifest(t, text)
		if err != nil {
			t.Fatal(err)
		}
		want.Tags = nil // init has no argument for them
		m, written, err := NewManifest(want.Settings)
		if err != nil {
			t.Fatal(err)
		}
		read, err := readManifest(t, written)
		if err != nil || !reflect.DeepEqual(read.Settings, want.Settings) || !reflect.DeepEqual(m, read) {
			t.Errorf("%v\n%s\nis read as\n%+v\nwant\n%+v", err, written, read, want)
		}
	}
	s, err := readManifest(t, manifest)
	if err != nil {
		t.Fatal(err)
	}
	s.Source.Git = "https://someone:t0ken@example.com/process.git"
	if _, _, err := NewManifest(s.Settings); err == nil || !strings.Contains(err.Error(), "source.git contains a user name, a password or a token") || strings.Contains(err.Error(), "t0ken") {
		t.Errorf("a token in the URL: %v", err)
	}
	s.Source.Git, s.Source.Ref = "https://example.com/process.git", "a\x7fb\nformat = 1"
	if _, _, err := NewManifest(s.Settings); err == nil {
		t.Error("a control character is accepted")
	}
}

const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAABAgMEBQYHCAkKCwwNDg8QERITFBUWFxgZGhscHR4f"

// wired is the manifest with wiring and two signers.
var wired = strings.Replace(manifest, "\n[source]", "wiring = [\"claude-code\"]\n\n[signers]\nnotes = \""+key+" a comment\"\nother = \""+key+"\"\n\n[source]", 1)

func TestManifestWithWiring(t *testing.T) {
	m, err := readManifest(t, wired)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Wiring, []string{"claude-code"}) || len(m.Signers) != 2 || m.Signers["notes"] != m.Signers["other"] || m.Signers["notes"] == (sshsig.Key{}) {
		t.Errorf("got %v and %v", m.Wiring, m.Signers)
	}
	// An empty list is the same as none.
	if m, err := readManifest(t, strings.Replace(manifest, "\n[source]", "wiring = []\n\n[source]", 1)); err != nil || len(m.Wiring) != 0 {
		t.Errorf("an empty list: %v, %v", m, err)
	}

	const secret = "c2VjcmV0"
	const private = "-----BEGIN OPENSSH PRIVATE KEY-----\n" + secret + "\n-----END OPENSSH PRIVATE KEY-----\n"
	for _, c := range [][3]string{
		{`["claude-code"]`, `["cursor"]`, `:4: wiring contains "cursor", which is not a harness that packages are for; there are claude-code`},
		{`["claude-code"]`, `["claude-code", "claude-code"]`, ":4: wiring lists claude-code twice"},
		{`["claude-code"]`, `"claude-code"`, ":4: wiring has the wrong type"},
		{`["claude-code"]`, `[]`, ":6: signers is there without wiring"},
		{"wiring = [\"claude-code\"]\n", "", ":5: signers is there without wiring"},
		{"notes = ", "Notes = ", ":7: signers.Notes must be named like an adapter"},
		{key + " a comment", "", ":7: signers.notes cannot be used: this is not a public key"},
		{key + " a comment", secret, ":7: signers.notes cannot be used: this is not a public key"},
		{key + " a comment", "ssh-rsa AAAA" + secret, "the key has the type ssh-rsa"},
		{"\"" + key + " a comment\"", `"""` + private + `"""`, "this is a private key"},
		{"\"" + key + " a comment\"", private, "this is a private key"}, // not valid TOML either
		{"\"" + key + " a comment\"", "3", "signers.notes has the wrong type"},
	} {
		_, err := readManifest(t, replaced(t, wired, [2]string{c[0], c[1]}))
		if err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%q: got error %v, want one with %q", c[1], err, c[2])
		} else if strings.Contains(err.Error(), secret) {
			t.Errorf("the error repeats the key: %v", err)
		}
	}
	if _, err := readManifest(t, strings.Replace(manifest, "[source]", "[signers]\n[source]", 1)); err == nil {
		t.Error("an empty table signers is accepted without wiring")
	}
}

func replaced(t *testing.T, text string, change [2]string) string {
	t.Helper()
	if !strings.Contains(text, change[0]) {
		t.Fatalf("no %q in\n%s", change[0], text)
	}
	return strings.Replace(text, change[0], change[1], 1)
}

func TestManifestDefects(t *testing.T) {
	const secret = "s3cret"
	for _, c := range [][3]string{
		{"format = 0", "format = 1", ".bahamas.toml:1: format must be 0"},
		{"format = 0\n", "", "format must be 0"},
		{"format = 0", "format = 0\nlevel = 2", ":2: unknown key level"},
		{"[source]", "[source]\ncommit = \"x\"", ":6: unknown key source.commit"},
		{`targets = ["cursor-rules", "claude-md"]`, "", "targets must list at least one of agents-md"},
		{`"cursor-rules", "claude-md"`, "", ":2: targets must list at least one of agents-md"},
		{`"cursor-rules"`, `"claude"`, `:2: targets contains "claude", which is not a target`},
		{`"cursor-rules"`, `"claude-md"`, ":2: targets lists claude-md twice"},
		{`"b", "a"`, `"A"`, `:3: tags contains "A", which is not a lower-case word`},
		{`"b", "a"`, `"a", "a"`, ":3: tags lists a twice"},
		{`["b", "a"]`, `"a"`, ":3: tags has the wrong type"},
		{"git = \"https://example.com/process.git\"\n", "", ":5: source.git is missing"},
		{"https://", "https://" + secret + "@", ":6: source.git contains a user name, a password or a token"},
		{"https://", "https://user:" + secret + "@", ":6: source.git contains a user name, a password or a token"},
		{"https://", "http://", ":6: source.git has to start with https:// or ssh://"},
		{"ref = \"main\"\n", "", ":5: source.ref is missing"},
		{`"main"`, `"a\nb"`, ":7: source.ref contains a line break"},
		{`"main"`, `"HEAD"`, ":7: source.ref cannot be HEAD"},
		{`"main"`, `"head"`, ":7: source.ref cannot be HEAD"},
		{"process = \"process\"\n", "", ":5: source.process is missing"},
		{`"process"`, `"../process"`, ":8: source.process has to be a path inside"},
		{"binding = \"bindings/house.toml\"\n", "", ":5: source.binding is missing"},
		{`"bindings/house.toml"`, `"/house.toml"`, ":9: source.binding has to be a path inside"},
		{"[params.github]", "[params.GitHub]", "params.GitHub must be named like an adapter"},
		{"repo = ", "\"a.b\" = ", `:12: params.github."a.b" must have a lower-case word as its name`},
		{`"example/\"quoted\" ü"`, `""`, ":12: params.github.repo is missing"},
		{`"example/\"quoted\" ü"`, `"{{x}}"`, ":12: params.github.repo contains {{"},
		{`"example/\"quoted\" ü"`, "3", ":12: params.github.repo has the wrong type"},
	} {
		_, err := readManifest(t, replaced(t, manifest, [2]string{c[0], c[1]}))
		if err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%q: got error %v, want one with %q", c[1], err, c[2])
		} else if strings.Contains(err.Error(), secret) {
			t.Errorf("the error repeats the password: %v", err)
		}
	}
}

// overlaid is the manifest with a profile and two overlays.
var overlaid = strings.Replace(strings.Replace(manifest, "\ntags", "\nprofile = \"service\"\ntags", 1),
	"house.toml\"\n", "house.toml\"\noverlays = [\"overlays/b\", \"overlays/a\"]\n", 1)

func TestManifestWithProfileAndOverlays(t *testing.T) {
	m, err := readManifest(t, overlaid)
	if err != nil {
		t.Fatal(err)
	}
	if m.Profile != "service" || !slices.Equal(m.Source.Overlays, []string{"overlays/a", "overlays/b"}) {
		t.Errorf("got %q and %q", m.Profile, m.Source.Overlays)
	}
	if m, err := readManifest(t, strings.Replace(manifest, "[source]", "[source]\noverlays = []", 1)); err != nil || len(m.Source.Overlays) != 0 {
		t.Errorf("an empty list: %v, %v", m, err)
	}
	for _, c := range [][3]string{
		{`"service"`, `"Service"`, ":3: profile is not a lower-case word"},
		{`"service"`, `""`, ":3: profile is not a lower-case word"},
		{`"service"`, `["service"]`, ":3: profile has the wrong type"},
		{`["overlays/b", "overlays/a"]`, `"overlays/a"`, ":11: source.overlays has the wrong type"},
		{`"overlays/b"`, `"overlays/a"`, ":11: source.overlays lists overlays/a twice"},
		{`"overlays/b"`, `"../b"`, `:11: source.overlays contains "../b", which has to be a path inside the source repository`},
		{`"overlays/b"`, `"/b"`, `:11: source.overlays contains "/b", which has to be a path`},
		{`"overlays/b"`, `"overlays/b/"`, `:11: source.overlays contains "overlays/b/", which has to be a path`},
		{`"overlays/b"`, `"-b"`, `:11: source.overlays contains "-b", which starts with -`},
		{`"overlays/b"`, `""`, `:11: source.overlays contains "", which has to be a path`},
		{`"overlays/b"`, `"a\u001bb"`, "which contains a control character"},
	} {
		if _, err := readManifest(t, replaced(t, overlaid, [2]string{c[0], c[1]})); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%q: got error %v, want one with %q", c[1], err, c[2])
		}
	}
}

func TestChanged(t *testing.T) {
	read := func(text string) Settings {
		t.Helper()
		m, err := readManifest(t, text)
		if err != nil {
			t.Fatal(err)
		}
		return m.Settings
	}
	a := read(overlaid)
	if changed := a.Changed(read(strings.Replace(overlaid, "service", "library", 1))); !slices.Equal(changed, []string{"profile"}) {
		t.Errorf("another profile: %v", changed)
	}
	if !a.Source.Equal(read(strings.Replace(overlaid, `"overlays/b", "overlays/a"`, `"overlays/a", "overlays/b"`, 1)).Source) {
		t.Error("the order of the overlays has a meaning")
	}
	for _, change := range [][2]string{{`"overlays/b", `, ""}, {`"overlays/b"`, `"overlays/c"`}, {"process.git", "other.git"}, {`"main"`, `"v1"`}, {`"process"`, `"p"`}, {"house", "home"}} {
		b := read(replaced(t, overlaid, change))
		if a.Source.Equal(b.Source) || len(a.Changed(b)) != 0 {
			t.Errorf("%v: the source is the same, or more changed: %v", change, a.Changed(b))
		}
	}
}

func exampleLock(t *testing.T) Lock {
	t.Helper()
	s, err := readManifest(t, manifest)
	if err != nil {
		t.Fatal(err)
	}
	digest := Digest([]byte("x"))
	return Lock{
		Bahamas: "v0.2.0", Settings: s.Settings, Commit: strings.Repeat("a", 40),
		Process:  Process{"nassau", "1.0.0", "NASSAU.md", digest},
		Binding:  Binding{"house", digest},
		Adapters: map[string]string{"notes": digest, "git": Builtin},
		Outputs:  map[string]string{"NASSAU.md": digest, ".cursor/rules/nassau.mdc": digest},
	}
}

func wiredLock(t *testing.T) Lock {
	t.Helper()
	m, err := readManifest(t, wired)
	if err != nil {
		t.Fatal(err)
	}
	l := exampleLock(t)
	l.Settings = m.Settings
	l.Packages = map[string]string{"notes": Digest([]byte("x")), "a": Digest([]byte("y"))}
	return l
}

func overlaidLock(t *testing.T) Lock {
	t.Helper()
	m, err := readManifest(t, overlaid)
	if err != nil {
		t.Fatal(err)
	}
	l := exampleLock(t)
	l.Settings = m.Settings
	l.Overlays = map[string]string{"overlays/b": Digest([]byte("x")), "overlays/a": Digest([]byte("y"))}
	return l
}

func TestLockWithProfileAndOverlays(t *testing.T) {
	text := overlaidLock(t).String()
	x, y := Digest([]byte("x")), Digest([]byte("y"))
	table := "[overlays]\n\"overlays/a\" = \"" + y + "\"\n\"overlays/b\" = \"" + x + "\"\n"
	for _, s := range []string{"]\nprofile = \"service\"\ntags = [", "\"\noverlays = [\"overlays/a\", \"overlays/b\"]\ncommit = ", "\n\n" + table + "\n[adapters]\n"} {
		if !strings.Contains(text, s) {
			t.Errorf("no %q in\n%s", s, text)
		}
	}
	for _, c := range [][3]string{
		{`"service"`, `"Service"`, "profile is not a lower-case word"},
		{table, "", "overlays does not have the same overlays as source.overlays"},
		{`["overlays/a", "overlays/b"]`, `["overlays/a"]`, "overlays does not have the same overlays as source.overlays"},
		{`["overlays/a", "overlays/b"]`, `["overlays/a", "overlays/c"]`, "overlays does not have the same overlays as source.overlays"},
		{`["overlays/a", "overlays/b"]`, `["overlays/a", "../b"]`, "which has to be a path inside the source"},
		{`"overlays/a" = "` + y, `"overlays/a" = "`, `overlays."overlays/a" is not a SHA-256 digest`},
	} {
		if _, err := parseLock([]byte(replaced(t, text, [2]string{c[0], c[1]}))); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%q: got error %v, want one with %q", c[1], err, c[2])
		}
	}
}

// The file was written by the code before there was wiring. Without wiring, a profile and overlays, the lock
// may not change, or every repository would have to write a new one.
func TestLockWithoutWiring(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("testdata", "without-wiring.lock"))
	if err != nil {
		t.Fatal(err)
	}
	l := exampleLock(t)
	for range 2 {
		if l.String() != string(want) {
			t.Errorf("got\n%s\nwant\n%s", l, want)
		}
		l.Wiring, l.Packages = []string{}, map[string]string{}
		l.Source.Overlays, l.Overlays = []string{}, map[string]string{}
	}
}

func TestLockWithWiring(t *testing.T) {
	text := wiredLock(t).String()
	x, y := Digest([]byte("x")), Digest([]byte("y"))
	for _, s := range []string{"\ntags = [\"a\", \"b\"]\nwiring = [\"claude-code\"]\n\n[source]\n", "\n\n[packages]\na = \"" + y + "\"\nnotes = \"" + x + "\"\n\n[outputs]\n"} {
		if !strings.Contains(text, s) {
			t.Errorf("no %q in\n%s", s, text)
		}
	}
	if strings.Contains(text, "signers") || strings.Contains(text, "AAAA") {
		t.Errorf("the lock repeats a key:\n%s", text)
	}
	for _, c := range [][3]string{
		{`["claude-code"]`, `["cursor"]`, "which is not a harness"},
		{"wiring = [\"claude-code\"]\n", "", "packages and wiring can only be there together"},
		{"a = \"" + y + "\"\nnotes = \"" + x + "\"\n", "", "packages and wiring can only be there together"},
		{`a = "` + y, `a = "`, "packages.a is not a SHA-256 digest"},
		{`a = "` + y, `"../a" = "` + y, `packages."../a" is not named like an adapter`},
		{"[packages]", "[signers]\nx = \"y\"\n[packages]", "unknown key signers"},
	} {
		_, err := parseLock([]byte(replaced(t, text, [2]string{c[0], c[1]})))
		if err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%q: got error %v, want one with %q", c[1], err, c[2])
		}
	}
}

func TestLockIsReadAsItWasWritten(t *testing.T) {
	bare := exampleLock(t)
	bare.Tags, bare.Params, bare.Adapters = nil, nil, nil
	for _, l := range []Lock{exampleLock(t), bare, wiredLock(t), overlaidLock(t)} {
		text := l.String()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, LockName), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		got, raw, err := ReadLock(dir)
		if err != nil {
			t.Fatalf("%v\n%s", err, text)
		}
		if raw != text || got.String() != text {
			t.Errorf("got\n%s\nwant\n%s", got, text)
		}
	}
	if l, _, err := ReadLock(t.TempDir()); l != nil || err != nil {
		t.Errorf("without a file: %v, %v", l, err)
	}
}

func TestLockDefects(t *testing.T) {
	text := exampleLock(t).String()
	digest := Digest([]byte("x"))
	for _, c := range [][3]string{
		{`bahamas = "v0.2.0"`, `bahamas = ""`, ":3: bahamas is missing"},
		{`bahamas = "v0.2.0"`, `bahamas = "\u001b[2J"`, ":3: bahamas contains a control character"},
		{`"claude-md"`, `"claude"`, "which is not a target"},
		{strings.Repeat("a", 40), "main", "source.commit has to be a complete commit id"},
		{`"nassau"`, `"Nassau"`, "process.name is not a lower-case word"},
		{`"1.0.0"`, `"1"`, "process.version is not a semantic version"},
		{`output = "NASSAU.md"`, `output = "../NASSAU.md"`, "process.output is not a path in this repository"},
		{digest, "x", "process.sha256 is not a SHA-256 digest"},
		{`notes = "` + digest, `notes = "x`, "adapters.notes is not a SHA-256 digest"},
		{`"NASSAU.md" = "` + digest, `"/etc/x" = "` + digest, `outputs."/etc/x" is not a path in this repository`},
		{`"NASSAU.md" = "` + digest, `"NASSAU.md" = "x`, `outputs."NASSAU.md" is not a SHA-256 digest`},
		{"[binding]", "[binding]\nmore = 1", "unknown key binding.more"},
		{`name = "house"`, `name = ""`, "binding.name is missing"},
		{"name = \"house\"\nsha256 = \"" + digest, "name = \"house\"\nsha256 = \"x", "binding.sha256 is not a SHA-256 digest"},
		{"[adapters]\n", "[adapters]\n\"\\u001b\" = \"x\"\n", `adapters."\x1b" is not a SHA-256 digest`},
	} {
		_, err := parseLock([]byte(replaced(t, text, [2]string{c[0], c[1]})))
		if err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%q: got error %v, want one with %q", c[1], err, c[2])
		}
	}
}

func TestRecorder(t *testing.T) {
	r := NewRecorder(fstest.MapFS{"b": {Data: []byte("2")}, "a": {Data: []byte("1")}, "c": {Data: []byte("3")}})
	for _, name := range []string{"b", "a", "nope"} {
		r.ReadFile(name)
	}
	// printf 1 >a; printf 2 >b; sha256sum a b | sha256sum
	if want := Digest([]byte(Digest([]byte("1")) + "  a\n" + Digest([]byte("2")) + "  b\n")); r.All() != want {
		t.Errorf("got %s, want %s", r.All(), want)
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0}, {"1.0.0", "1.0.0-rc.1", 0}, {"1.0.0", "1.0.1", 1}, {"1.0.9", "1.0.10", 1},
		{"1.9.0", "1.10.0", 2}, {"1.9.9", "2.0.0", 3}, {"9.0.0", "10.0.0", 3}, {"0.9.0", "1.0.0-rc.1", 3},
		{"2.0.0", "1.9.9", -3}, {"1.2.0", "1.1.9", -2}, {"1.0.10", "1.0.9", -1}, {"1.0.0", "99999999999999999999.0.0", 3},
	} {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("%s to %s: got %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
