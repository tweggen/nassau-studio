package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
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

func readManifest(t *testing.T, text string) (*Settings, error) {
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

func exampleLock(t *testing.T) Lock {
	t.Helper()
	s, err := readManifest(t, manifest)
	if err != nil {
		t.Fatal(err)
	}
	digest := Digest([]byte("x"))
	return Lock{
		Bahamas: "v0.2.0", Settings: *s, Commit: strings.Repeat("a", 40),
		Process:  Process{"nassau", "1.0.0", "NASSAU.md", digest},
		Binding:  Binding{"house", digest},
		Adapters: map[string]string{"notes": digest, "git": Builtin},
		Outputs:  map[string]string{"NASSAU.md": digest, ".cursor/rules/nassau.mdc": digest},
	}
}

func TestLockIsReadAsItWasWritten(t *testing.T) {
	bare := exampleLock(t)
	bare.Tags, bare.Params, bare.Adapters = nil, nil, nil
	for _, l := range []Lock{exampleLock(t), bare} {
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
