package wiring

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/sshsig"
	"go.nassau-records.de/bahamas/internal/sshsig/sshsigtest"
)

const valid = `format = 0
name = "tool"
version = "1.2.3-rc.1"
files = [
  "skills/a/SKILL.md",
  "hooks/start.sh",
  "hooks/Common_1.sh",
  "skills/a-b/SKILL.md",
  "skills/a-b/lib/wiring.toml",
]
generates = [".tool/briefing.md", "LOCAL.md"]
machine = "The tool has to be installed."

[[hook]]
event = "SessionStart"
matcher = "startup|resume"
run = "hooks/start.sh"
timeout = 60

[[hook]]
event = "PreToolUse"
run = "hooks/start.sh"
timeout = 1

[[hook]]
event = "UserPromptSubmit"
run = "hooks/Common_1.sh"
timeout = 20
`

// adapterDir returns what lies in the directory of an adapter with a valid package.
func adapterDir() fstest.MapFS {
	const p = "claude-code/"
	return fstest.MapFS{
		"adapter.toml":                   {Data: []byte("not read here")},
		"other/file":                     {},
		p + "wiring.toml":                {Data: []byte(valid)},
		p + "package.sig":                {Data: []byte("signed\r\n")},
		p + "hooks/start.sh":             {Data: []byte("echo start\n")},
		p + "hooks/Common_1.sh":          {Data: []byte("echo é\n")},
		p + "skills/a/SKILL.md":          {Data: []byte("# A\n")},
		p + "skills/a-b/SKILL.md":        {Data: []byte("# B\n")},
		p + "skills/a-b/lib/wiring.toml": {},
	}
}

// checkDefects compares the defects in err with the beginnings of the wanted ones, which name their
// places inside the directory of the adapter.
func checkDefects(t *testing.T, err error, want ...string) {
	t.Helper()
	var defects diag.Problems
	if !errors.As(err, &defects) || len(defects) != len(want) {
		t.Fatalf("want %d defects, got:\n%v", len(want), err)
	}
	for i, d := range defects {
		if !strings.HasPrefix(d.Error(), "dir/"+want[i]) {
			t.Errorf("defect %d is\n  %s\nwant\n  dir/%s", i+1, d.Error(), want[i])
		}
	}
}

func TestValid(t *testing.T) {
	packages, err := Load(adapterDir(), "dir", "tool")
	if err != nil || len(packages) != 1 {
		t.Fatalf("%d packages, %v", len(packages), err)
	}
	p := packages[0]
	if len(p.Contents) != 6 || string(p.Contents[FileName]) != valid || string(p.Contents["hooks/start.sh"]) != "echo start\n" {
		t.Errorf("the contents are %q", p.Contents)
	}
	if string(p.Signature) != "signed\r\n" {
		t.Errorf("the signature is %q", p.Signature)
	}
	if got := strings.Join(p.Skills(), " "); got != "a-b a" {
		t.Errorf("the skills are %s", got)
	}
	p.Contents, p.Signature = nil, nil
	want := &Package{
		Harness: "claude-code", Name: "tool", Version: "1.2.3-rc.1",
		Files:     []string{"hooks/Common_1.sh", "hooks/start.sh", "skills/a-b/SKILL.md", "skills/a-b/lib/wiring.toml", "skills/a/SKILL.md"},
		Generates: []string{".tool/briefing.md", "LOCAL.md"},
		Machine:   "The tool has to be installed.",
		Hooks: []Hook{
			{"SessionStart", "startup|resume", "hooks/start.sh", 60},
			{"PreToolUse", "", "hooks/start.sh", 1},
			{"UserPromptSubmit", "", "hooks/Common_1.sh", 20},
		},
	}
	if !reflect.DeepEqual(p, want) {
		t.Errorf("got\n%+v\nwant\n%+v", p, want)
	}
}

// The digests are what sha256sum prints for these files.
func TestText(t *testing.T) {
	p := &Package{Harness: "claude-code", Name: "tool", Version: "1.2.3", Contents: map[string][]byte{
		"wiring.toml":         []byte("format = 0\n"),
		"skills/a/SKILL.md":   []byte("# A\n"),
		"skills/a-b/SKILL.md": []byte("# B\n"),
		"hooks/start.sh":      []byte("echo start\n"),
		"hooks/Z.sh":          nil,
	}}
	const want = `bahamas-package 0
tool 1.2.3 claude-code
e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  hooks/Z.sh
4a1c9a21a94d785d1a2625f8cd9aa2051b5670c3223c1845c4119a0af9fd7f49  hooks/start.sh
a81d3fbddd441e2d690b9c03c18251323a295c8eb8ebbfb81ca45b63bf8d5a06  skills/a-b/SKILL.md
aa1237b773c38dbddef583c4868aaea7a44c5237ea7923aecca5513764b42d80  skills/a/SKILL.md
a54420ab5b305346fa5bfad3a9190281f79390b22be44cb0549f9f830e4bed94  wiring.toml
`
	if got := p.Text(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Parse alone is for a wiring.toml whose files lie elsewhere.
func TestParse(t *testing.T) {
	p, err := Parse("dir/wiring.toml", []byte(valid), "claude-code", "tool")
	if err != nil {
		t.Fatal(err)
	}
	whole, err := Load(adapterDir(), "dir", "tool")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range p.Files {
		p.Contents[name] = adapterDir()["claude-code/"+name].Data
	}
	if p.Text() != whole[0].Text() {
		t.Errorf("got\n%s\nwant\n%s", p.Text(), whole[0].Text())
	}
	if p, err := Parse("dir/wiring.toml", []byte(valid), "claude-code", "other"); p != nil {
		t.Error("there is a package in spite of a defect")
	} else {
		checkDefects(t, err, "wiring.toml:2: name must be the name in adapter.toml")
	}
	_, err = Parse("dir/wiring.toml", []byte(strings.ReplaceAll(valid, "\n", "\r\n")), "claude-code", "tool")
	checkDefects(t, err, "wiring.toml:1: contains a carriage return")
}

// Defects in wiring.toml. The files are there for the valid one.
func TestKeys(t *testing.T) {
	// Another path in files, beside the valid ones.
	const lib = `"skills/a-b/lib/wiring.toml",`
	name := func(path string) string { return lib + "\n  \"" + path + "\"," }
	const (
		neither  = `which is neither hooks/<file> nor skills/<skill>/<path>`
		others   = `which has other characters than letters`
		dot      = `which has a part that starts with a dot`
		endDot   = `which has a part that ends with a dot`
		star     = `which can have only one *, that of *.tmp at its end`
		noDir    = `which needs a directory in front of a name with a *`
		slash    = `which is empty or has a / too many`
		reserved = `which has a name that is reserved for Bahamas`
		device   = `which Windows reserves for a device, also with an extension`
	)
	type test struct {
		name, old, new string
		want           []string
	}
	tests := []test{
		{"unknown key", `name = "tool"`, "name = \"tool\"\nnope = 1", []string{"3: unknown key nope"}},
		{"unknown key of a hook", "timeout = 60", "timeout = 60\nshell = \"sh\"", []string{"19: unknown key hook.shell"}},
		{"key in another case", "timeout = 60", "Timeout = 60", []string{"18: unknown key hook.Timeout: write timeout, in lower case"}},
		{"plain table for a hook", valid[strings.Index(valid, "[[hook]]"):], "[hook]\nevent = \"SessionStart\"\nrun = \"hooks/start.sh\"\ntimeout = 5\n",
			[]string{"14: hook is a list of tables: write [[hook]], also if there is only one"}},
		{"no TOML", `name = "tool"`, "name =", []string{"2: "}},
		{"other format", "format = 0", "format = 1", []string{"1: format must be 0"}},
		{"no format", "format = 0", "", []string{" format must be 0"}},

		{"other name", `"tool"`, `"other"`, []string{"2: name must be the name in adapter.toml"}},
		{"no name", `name = "tool"`, "", []string{" name must be"}},
		{"version", "1.2.3-rc.1", "1.2", []string{"3: version must be a semantic version"}},
		{"version with build metadata", "1.2.3-rc.1", "1.2.3+4", []string{"3: version must be a semantic version"}},
		{"no version", `version = "1.2.3-rc.1"`, "", []string{" version must be"}},

		{"generated twice", `"LOCAL.md"`, `"LOCAL.md", "LOCAL.md"`, []string{"11: generates names LOCAL.md twice"}},
		{"pattern twice", `"LOCAL.md"`, `"a/*.tmp", "a/*.tmp"`, []string{"11: generates names a/*.tmp twice"}},
		{"pattern, other case", `"LOCAL.md"`, `"a/b*.tmp", "a/B*.tmp"`, []string{"11: generates names a/b*.tmp and a/B*.tmp, which differ only"}},
		{"generated, other case", `"LOCAL.md"`, `"LOCAL.md", "local.md"`, []string{"11: generates names LOCAL.md and local.md, which differ only"}},
		{"machine empty", `"The tool has to be installed."`, `""`, []string{"12: machine is empty"}},
		{"machine blank", `"The tool has to be installed."`, `"  "`, []string{"12: machine is blank"}},
		{"machine on two lines", "The tool", `The\ntool`, []string{"12: machine contains a line break"}},
		{"machine with a control character", "The tool", `The\u001btool`, []string{"12: machine contains a control character"}},
		{"machine turned around", "The tool", `The\u202Etool`, []string{"12: machine contains the character U+202E, which can hide something"}},
		{"machine with a placeholder", "The tool", `{{param.x}}`, []string{"12: machine contains {{"}},

		{"other event", "SessionStart", "Stop", []string{"14: hook.event must be one of SessionStart, UserPromptSubmit, PreToolUse"}},
		{"no event", `event = "PreToolUse"`, "", []string{"20: hook.event must be"}},
		{"matcher empty", `"startup|resume"`, `""`, []string{"14: hook.matcher is empty"}},
		{"matcher on two lines", "startup|resume", `startup\r`, []string{"14: hook.matcher contains a line break"}},
		{"matcher with a control character", "startup|resume", `a\u0007`, []string{"14: hook.matcher contains a control character"}},
		{"matcher turned around", "startup|resume", `a\u2066b`, []string{"14: hook.matcher contains the character U+2066, which can hide something"}},
		{"run is not in files", "run = \"hooks/start.sh\"\ntimeout = 60", "run = \"hooks/stop.sh\"\ntimeout = 60", []string{"14: hook.run must be one of files"}},
		{"run is a file of a skill", "run = \"hooks/start.sh\"\ntimeout = 60", "run = \"skills/a/SKILL.md\"\ntimeout = 60", []string{"14: hook.run must be one of files, below hooks/"}},
		{"no run", "run = \"hooks/start.sh\"\ntimeout = 60", "timeout = 60", []string{"14: hook.run must be"}},
		{"timeout of 0", "timeout = 60", "timeout = 0", []string{"14: hook.timeout is required and must be from 1 to 60"}},
		{"timeout of 61", "timeout = 60", "timeout = 61", []string{"14: hook.timeout is required"}},
		{"no timeout", "timeout = 60", "", []string{"14: hook.timeout is required"}},
		{"timeout with a fraction", "timeout = 60", "timeout = 1.5", []string{"18: hook.timeout has the wrong type"}},
		{"same hook twice", "event = \"PreToolUse\"\nrun", "event = \"SessionStart\"\nmatcher = \"startup|resume\"\nrun", []string{"20: hook runs the same file at the same event"}},

		{"same script and event, other matcher", "event = \"PreToolUse\"\nrun", "event = \"SessionStart\"\nmatcher = \"clear\"\nrun", nil},

		{"no files", valid[strings.Index(valid, "files ="):strings.Index(valid, "generates")], "files = []\n", []string{
			"4: files is missing or empty", "8: hook.run", "14: hook.run", "19: hook.run"}},
		{"no key files", valid[strings.Index(valid, "files ="):strings.Index(valid, "generates")], "", []string{
			" files is missing or empty", "7: hook.run", "13: hook.run", "18: hook.run"}},
		{"file twice", lib, lib + lib, []string{"4: files names skills/a-b/lib/wiring.toml twice"}},
		{"no SKILL.md", `  "skills/a/SKILL.md",`, `  "skills/a/skill.md",`, []string{"4: files does not name skills/a/SKILL.md"}},
	}
	for path, why := range map[string]string{
		"": slash, "/hooks/a": slash, "hooks/a/": slash, "hooks//a": slash,
		"hooks/a b": others, "hooks/ä": others, `hooks/a\\b`: others, `hooks/a\nb`: others, "hooks/a:b": others, "hooks/a-*.tmp": others,
		"hooks/.a": dot, ".hooks/a": dot, "skills/a/.b/c": dot, "skills/a/..b": dot,
		"hooks/a.": endDot, "skills/a/../b": endDot, "./hooks/a": endDot, "skills/a-b/c./d": endDot,
		"hooks": neither, "a.sh": neither, "wiring.toml": neither, "package.sig": neither, "Hooks/a": neither,
		"hooks/a/b": neither, "skills/a": neither, "lib/a/b": neither,
		"hooks/wiring.toml": reserved, "hooks/Wiring.TOML": reserved, "hooks/package.sig": reserved, "hooks/PACKAGE.sig": reserved,
		"hooks/nul": device, "hooks/con.sh": device, "hooks/Aux.tar.gz": device, "hooks/PRN": device, "skills/nul/SKILL.md": device,
		"skills/a/com1/x": device, "skills/a/COM9.txt": device, "skills/a/lpt1": device, "skills/a/Lpt9.md": device,
	} {
		tests = append(tests, test{"file " + path, lib, name(path), []string{"4: files names "}})
		tests[len(tests)-1].want[0] += quoteTOML(path) + ", " + why
	}
	for path, others := range map[string]string{
		"hooks/START.sh":    "hooks/start.sh and hooks/START.sh",
		"skills/A/x":        "skills/a and skills/A",
		"skills/a-b/LIB/x":  "skills/a-b/lib and skills/a-b/LIB",
		"skills/a-b/lib2/x": "", // the same beginning, but another directory
		// Almost the name of a device.
		"hooks/console.sh": "", "hooks/a.con": "", "hooks/com0": "", "hooks/lpt": "", "hooks/com10.sh": "", "hooks/nul-1": "", "hooks/xcom1": "",
	} {
		want := []string{"4: files names " + others + ", which differ only in upper and lower case"}
		if others == "" {
			want = nil
		}
		if path == "skills/A/x" {
			want = append(want, "4: files does not name skills/A/SKILL.md")
		}
		tests = append(tests, test{"spelling " + path, lib, name(path), want})
	}
	for path, why := range map[string]string{
		"": slash, "/a": slash, "a/": slash, "a//b": slash, "a b": others, "a/?.tmp": others, "a/[b]*.tmp": others, `a/\\*.tmp`: others, "a/!*.tmp": others,
		".": endDot, "../a": endDot, "a/../b": endDot, "a/./b": endDot, "a.": endDot,
		".git": "which is in the directory of Git", ".git/config": "which is in the directory of Git", ".Git/a": "which is in the directory of Git",
		"a/.git/b": "which is in the directory of Git",
		"nul":      device, "a/Con.md": device, "com1/a": device,

		"*.md": star, "a/b-*": star, "a/*": star, "a/*.md": star, "a/*.TMP": star, "a/*b.tmp": star, "a/*.tmp/b": star, "a/*.tmp.md": star,
		"a/**.tmp": star, "a/*-*.tmp": star, "*/a.tmp": star, "*/*.tmp": star, "**/*.tmp": star,
		"*.tmp": noDir, ".beacon-*.tmp": noDir,
		"/*.tmp": slash, "/a/*.tmp": slash, "a//*.tmp": slash, "../*.tmp": endDot, "a./*.tmp": endDot,
		".git/*.tmp": "which is in the directory of Git", "a/.Git/b-*.tmp": "which is in the directory of Git",
		"nul/*.tmp": device, "a/con.*.tmp": device,
	} {
		tests = append(tests, test{"generated " + path, `"LOCAL.md"`, quoteTOML(path), []string{"11: generates names " + quoteTOML(path) + ", " + why}})
	}
	for path, kept := range map[string]string{
		".bahamas.toml": "", ".bahamas.lock": "", ".gitignore": "", ".gitattributes": "", ".claude/settings.json": "",
		".GitIgnore": ".gitignore", ".Claude/Settings.json": ".claude/settings.json",
		".claude/hooks/tool/a.log": ".claude/hooks", ".claude/skills/a": ".claude/skills", ".Claude/HOOKS/a": ".claude/hooks",
		".claude/hooks": "", ".claude/skills": "", ".claude": ".claude/settings.json",
		".claude/hooks/*.tmp": ".claude/hooks", ".Claude/Skills/a/b-*.tmp": ".claude/skills",
	} {
		if kept == "" {
			kept = path
		}
		tests = append(tests, test{"generated " + path, `"LOCAL.md"`, quoteTOML(path), []string{"11: generates names " + quoteTOML(path) + ", which would keep " + kept + " out of Git"}})
	}
	for _, path := range []string{".gitignored", ".claude/briefing.md", ".claude/hooks.log", ".claude/settings.local.json", "a/.b/c", "git/a", "..a",
		".beacon/.beacon-*.tmp", ".beacon/*.tmp", ".claude/.tool-*.tmp", "a/b/c*.tmp", "a/b.*.tmp", "a/au*.tmp", "a/com*.tmp"} {
		tests = append(tests, test{"generated " + path, `"LOCAL.md"`, quoteTOML(path), nil})
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Count(valid, tt.old) != 1 {
				t.Fatalf("%q is in the valid file %d times", tt.old, strings.Count(valid, tt.old))
			}
			_, err := Parse("dir/wiring.toml", []byte(strings.Replace(valid, tt.old, tt.new, 1)), "claude-code", "tool")
			if tt.want == nil {
				if err != nil {
					t.Error(err)
				}
				return
			}
			want := make([]string, len(tt.want))
			for i, w := range tt.want {
				want[i] = "wiring.toml:" + w
			}
			checkDefects(t, err, want...)
		})
	}
}

// The directory of the hooks in a repository has the name of the package.
func TestDeviceAsName(t *testing.T) {
	for name, reserved := range map[string]bool{"con": true, "aux": true, "lpt9": true, "cons": false, "com": false} {
		text := strings.Replace(valid, `"tool"`, `"`+name+`"`, 1)
		p, err := Parse("dir/wiring.toml", []byte(text), "claude-code", name)
		if !reserved {
			if err != nil || p.CheckPlaces() != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		checkDefects(t, err, `wiring.toml:2: name is "`+name+`", which Windows reserves for a device, also with an extension`)
		err = (&Package{Name: name}).CheckPlaces()
		if err == nil || !strings.Contains(err.Error(), "which Windows reserves for a device") {
			t.Errorf("CheckPlaces with the name %s: %v", name, err)
		}
	}
}

// quoteTOML quotes a path. The backslashes in the tests are already escaped.
func quoteTOML(path string) string { return `"` + path + `"` }

// A new event is a change of the format.
func TestEvents(t *testing.T) {
	for _, event := range []string{"PostToolUse", "sessionstart"} {
		_, err := Parse("w", []byte(strings.Replace(valid, "SessionStart", event, 1)), "claude-code", "tool")
		if err == nil || err.Error() != "w:14: hook.event must be one of SessionStart, UserPromptSubmit, PreToolUse" {
			t.Errorf("%s: %v", event, err)
		}
	}
}

func TestOptionalKeys(t *testing.T) {
	const text = `format = 0
name = "tool"
version = "1.0.0"
files = ["skills/a/SKILL.md"]
`
	if _, err := Parse("dir/wiring.toml", []byte(text), "claude-code", "tool"); err != nil {
		t.Error(err)
	}
}

// Defects of the files around a valid wiring.toml, or of one with a small change.
func TestFiles(t *testing.T) {
	const p = "claude-code/"
	text := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	link := func(to string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(to), Mode: fs.ModeSymlink | 0o777}
	}
	replace := func(name string, f *fstest.MapFile) func(fstest.MapFS) {
		return func(m fstest.MapFS) { m[name] = f }
	}
	tests := []struct {
		name   string
		change func(fstest.MapFS)
		want   []string // empty if the package stays valid
	}{
		{"missing file", func(m fstest.MapFS) { delete(m, p+"hooks/start.sh") }, []string{p + "wiring.toml:4: files names hooks/start.sh, which does not exist"}},
		{"missing file with a path that is wrong too", replace(p+"wiring.toml", text(strings.Replace(valid, `"hooks/Common_1.sh",`, `"hooks/Common_1.sh", "../x",`, 1))),
			[]string{p + `wiring.toml:4: files names "../x"`}},
		{"other spelling on disk", func(m fstest.MapFS) {
			m[p+"hooks/Start.sh"] = m[p+"hooks/start.sh"]
			delete(m, p+"hooks/start.sh")
		}, []string{p + "wiring.toml:4: files names hooks/start.sh, which does not exist", p + "hooks/Start.sh: is not in files"}},
		{"file too many", replace(p+"hooks/more.sh", text("")), []string{p + "hooks/more.sh: is not in files of wiring.toml"}},
		{"file too many at the top", replace(p+"README.md", text("")), []string{p + "README.md: is not in files"}},
		{"hidden file too many", replace(p+"skills/a/.x", text("")), []string{p + "skills/a/.x: is not in files"}},
		{"second package.sig", replace(p+"skills/a/package.sig", text("")), []string{p + "skills/a/package.sig: is not in files"}},
		{"package.sig beside the hooks", replace(p+"hooks/package.sig", text("")), []string{p + "hooks/package.sig: is not in files"}},
		{"second wiring.toml", replace(p+"skills/wiring.toml", text("")), []string{p + "skills/wiring.toml: is not in files"}},
		{"file is a directory", func(m fstest.MapFS) {
			delete(m, p+"hooks/start.sh")
			m[p+"hooks/start.sh"] = &fstest.MapFile{Mode: fs.ModeDir | 0o755}
		}, []string{p + "wiring.toml:4: files names hooks/start.sh, which does not exist"}},

		{"CRLF", replace(p+"hooks/start.sh", text("a\nb\r\nc\r\n")), []string{p + "hooks/start.sh:2: contains a carriage return"}},
		{"CR", replace(p+"skills/a/SKILL.md", text("a\rb\n")), []string{p + "skills/a/SKILL.md:1: contains a carriage return"}},
		{"CRLF in wiring.toml", replace(p+"wiring.toml", text(strings.ReplaceAll(valid, "\n", "\r\n"))), []string{p + "wiring.toml:1: contains a carriage return"}},
		{"NUL", replace(p+"hooks/start.sh", text("a\n\x00")), []string{p + "hooks/start.sh:2: contains the character U+0000"}},
		{"escape", replace(p+"hooks/start.sh", text("a\n\n# \x1b[2K\n")), []string{p + "hooks/start.sh:3: contains the character U+001B"}},
		{"backspace", replace(p+"skills/a/SKILL.md", text("a\b\n")), []string{p + "skills/a/SKILL.md:1: contains the character U+0008"}},
		{"DEL", replace(p+"hooks/start.sh", text("a\x7f\n")), []string{p + "hooks/start.sh:1: contains the character U+007F"}},
		{"control character above ASCII", replace(p+"hooks/start.sh", text("a\u009b\n")), []string{p + "hooks/start.sh:1: contains the character U+009B"}},
		{"text turned around", replace(p+"hooks/start.sh", text("a\n# \u202e x\n")), []string{p + "hooks/start.sh:2: contains the character U+202E"}},
		{"text turned around in wiring.toml", replace(p+"wiring.toml", text(valid+"# \u2066\n")), []string{p + "wiring.toml:29: contains the character U+2066"}},
		{"carriage return and escape", replace(p+"hooks/start.sh", text("a\r\n\x1b\n")), []string{p + "hooks/start.sh:1: contains a carriage return", p + "hooks/start.sh:2: contains the character U+001B"}},
		{"tab", replace(p+"hooks/start.sh", text("\techo\n")), nil},
		{"no UTF-8", replace(p+"hooks/start.sh", text("é\n\ufffd\n\xe9\n")), []string{p + "hooks/start.sh:3: is not valid UTF-8"}},
		{"byte order mark", replace(p+"hooks/start.sh", text("\ufeffecho\n")), []string{p + "hooks/start.sh:1: starts with a byte order mark"}},
		{"byte order mark in wiring.toml", replace(p+"wiring.toml", text("\ufeff"+valid)), nil},
		{"no line end", replace(p+"hooks/start.sh", text("echo")), nil},

		{"no signature", func(m fstest.MapFS) { delete(m, p+"package.sig") }, nil},
		{"signature is a link", replace(p+"package.sig", link("wiring.toml")), []string{p + "package.sig: is a symbolic link"}},
		{"signature is no regular file", replace(p+"package.sig", &fstest.MapFile{Mode: fs.ModeNamedPipe}), []string{p + "package.sig: is not a regular file"}},
		{"file is a link", replace(p+"hooks/start.sh", link("Common_1.sh")), []string{p + "hooks/start.sh: is a symbolic link"}},
		{"file is no regular file", replace(p+"hooks/start.sh", &fstest.MapFile{Mode: fs.ModeNamedPipe}), []string{p + "hooks/start.sh: is not a regular file"}},
		{"link to a directory", replace(p+"skills/c", link("a")), []string{p + "skills/c: is a symbolic link"}},
		{"wiring.toml is a link", replace(p+"wiring.toml", link("../adapter.toml")), []string{p + "wiring.toml: is a symbolic link"}},

		{"no wiring.toml", func(m fstest.MapFS) { delete(m, p+"wiring.toml") }, []string{"claude-code: has no wiring.toml"}},
		{"wiring.toml is a directory", func(m fstest.MapFS) {
			delete(m, p+"wiring.toml")
			m[p+"wiring.toml/x"] = text("")
		}, []string{"claude-code: has no wiring.toml"}},
		{"unknown harness", replace("codex/wiring.toml", text("")), []string{"codex: has a wiring.toml, but is not named after a harness; there are claude-code"}},
		{"other spelling of the harness", replace("Claude-Code/wiring.toml", text("")), []string{"Claude-Code: has a wiring.toml, but"}},
		{"link to a package", replace("codex", link("claude-code")), []string{"codex: has a wiring.toml, but"}},
		{"links to other things", func(m fstest.MapFS) {
			m["a"], m["b"], m["c"] = link("other"), link("adapter.toml"), link("nowhere")
		}, nil},
		{"wiring.toml outside of a directory", replace("wiring.toml", text("")), nil},
		{"wiring.toml deeper", replace("other/x/wiring.toml", text("")), nil},
		{"several defects", func(m fstest.MapFS) {
			m[p+"wiring.toml"] = text(strings.Replace(valid, "1.2.3-rc.1", "1", 1))
			m[p+"hooks/start.sh"] = text("\r\n")
			m[p+"more"] = text("")
		}, []string{p + "wiring.toml:3: version", p + "hooks/start.sh:1: contains a carriage return", p + "more: is not in files"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := adapterDir()
			tt.change(dir)
			packages, err := Load(dir, "dir", "tool")
			if tt.want != nil {
				checkDefects(t, err, tt.want...)
				// A package comes with the defects only if none of them is its own.
				if own := slices.ContainsFunc(tt.want, func(w string) bool { return strings.HasPrefix(w, "claude-code") }); own != (len(packages) == 0) {
					t.Errorf("there are %d packages", len(packages))
				}
			} else if err != nil || len(packages) != 1 {
				t.Errorf("%d packages, %v", len(packages), err)
			}
		})
	}
}

func TestDirectory(t *testing.T) {
	dir := adapterDir()
	maps.DeleteFunc(dir, func(name string, _ *fstest.MapFile) bool { return strings.HasPrefix(name, "claude-code/") })
	if packages, err := Load(dir, "dir", "tool"); err != nil || len(packages) != 0 {
		t.Errorf("without a package there are %d, %v", len(packages), err)
	}
	dir["claude-code"] = &fstest.MapFile{Data: []byte("other"), Mode: fs.ModeSymlink}
	_, err := Load(dir, "dir", "tool")
	checkDefects(t, err, "claude-code: is a symbolic link")
	dir["claude-code"] = &fstest.MapFile{}
	_, err = Load(dir, "dir", "tool")
	checkDefects(t, err, "claude-code: is not a directory")
}

// The name of the adapter is not known if adapter.toml has defects.
func TestUnknownAdapter(t *testing.T) {
	if _, err := Load(adapterDir(), "dir", ""); err != nil {
		t.Error(err)
	}
	if _, err := Load(adapterDir(), "dir", "other"); err == nil {
		t.Error("a package of another adapter is accepted")
	}
	_, err := Parse("dir/wiring.toml", []byte(strings.Replace(valid, `"tool"`, `"a b"`, 1)), "claude-code", "")
	checkDefects(t, err, "wiring.toml:2: name must be")
}

// An error names the whole path, like a defect.
func TestUnreadable(t *testing.T) {
	for name, want := range map[string]string{
		"claude-code/hooks/start.sh": "dir/claude-code/hooks/start.sh: ",
		"claude-code/package.sig":    "dir/claude-code/package.sig: ",
		"claude-code/hooks":          "dir/claude-code/hooks: ",
		"claude-code":                "dir/claude-code: ",
		".":                          "dir: ",
		"other":                      "", // nobody can say what it is, and it is no harness
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, adapterDir()); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.Chmod(file, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(file, 0o755) }) // or it cannot be deleted
			if f, err := os.Open(file); err == nil {
				f.Close()
				t.Skip("chmod does not keep this user from reading")
			}
			packages, err := Load(os.DirFS(dir), "dir", "tool")
			var defects diag.Problems
			if want == "" {
				if err != nil || len(packages) != 1 {
					t.Errorf("%d packages, %v", len(packages), err)
				}
			} else if err == nil || !strings.HasPrefix(err.Error(), want) || errors.As(err, &defects) {
				t.Errorf("error is %v, want %q", err, want)
			}
		})
	}
}

// The other tests use a file system in memory. This one shows that a real one gives the same.
func TestDisk(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, adapterDir()); err != nil {
		t.Fatal(err)
	}
	if packages, err := Load(os.DirFS(dir), "dir", "tool"); err != nil || len(packages) != 1 {
		t.Fatalf("%d packages, %v", len(packages), err)
	}
	hook := filepath.Join(dir, "claude-code", "hooks", "start.sh")
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("Common_1.sh", hook); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	if err := os.Symlink("adapter.toml", filepath.Join(dir, "link")); err != nil { // no package, so it is ignored
		t.Fatal(err)
	}
	_, err := Load(os.DirFS(dir), "dir", "tool")
	checkDefects(t, err, "claude-code/hooks/start.sh: is a symbolic link")
	if err := os.Rename(filepath.Join(dir, "claude-code"), filepath.Join(dir, "real")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(dir, "claude-code")); err != nil {
		t.Fatal(err)
	}
	_, err = Load(os.DirFS(dir), "dir", "tool")
	checkDefects(t, err, "claude-code: is a symbolic link", "real: has a wiring.toml, but")
}

// Each case changes a package that was signed as it was.
func TestVerify(t *testing.T) {
	signer, other := sshsigtest.New(), sshsigtest.New()
	key, err := sshsig.ParseKey(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	const doesNotFit = "does not fit the package: a file, the name, the version or the harness"
	for _, tt := range []struct {
		name   string
		change func(*Package)
		want   string // the beginning of the error; empty if there is none
	}{
		{"unchanged", func(*Package) {}, ""},
		{"not signed", func(p *Package) { p.Signature = nil }, "is missing, so the package is not signed"},
		{"empty signature", func(p *Package) { p.Signature = []byte{} }, "is not an SSH signature"},
		{"another key", func(p *Package) { p.Signature = other.Sign(Namespace, p.Text()) }, "is by the key SHA256:"},
		{"another namespace", func(p *Package) { p.Signature = signer.Sign("file", p.Text()) }, `is for the namespace "file", and not for "bahamas-package"`},
		{"changed file", func(p *Package) { p.Contents["hooks/start.sh"] = []byte("echo stop\n") }, doesNotFit},
		{"changed wiring.toml", func(p *Package) { p.Contents[FileName] = []byte(valid + "\n") }, doesNotFit},
		{"file without content", func(p *Package) { delete(p.Contents, "hooks/start.sh") }, doesNotFit},
		{"file too many", func(p *Package) { p.Contents["hooks/more.sh"] = nil }, doesNotFit},
		{"changed name", func(p *Package) { p.Name = "tools" }, doesNotFit},
		{"changed version", func(p *Package) { p.Version = "1.2.4" }, doesNotFit},
		{"changed harness", func(p *Package) { p.Harness = "codex" }, doesNotFit},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// The files do not have to come from Load.
			p, err := Parse("elsewhere", []byte(valid), "claude-code", "tool")
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range p.Files {
				p.Contents[name] = adapterDir()["claude-code/"+name].Data
			}
			p.Signature = signer.Sign("bahamas-package", p.Text())
			tt.change(p)
			err = p.Verify(key)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.HasPrefix(err.Error(), tt.want)) {
				t.Errorf("error is %v, want %q", err, tt.want)
			}
		})
	}
}

// The second example in the reference has to be valid and show every key.
func TestReference(t *testing.T) {
	page, err := os.ReadFile("../../docs/reference/adapters.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(strings.ReplaceAll(string(page), "\r\n", "\n"), "```toml\n")
	if len(blocks) != 3 {
		t.Fatalf("the reference has %d examples, want 2", len(blocks)-1)
	}
	example, _, _ := strings.Cut(blocks[2], "```")
	p, err := Parse("adapters.md", []byte(example), "claude-code", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Generates) == 0 || p.Machine == "" || !slices.ContainsFunc(p.Hooks, func(h Hook) bool { return h.Matcher != "" }) {
		t.Errorf("the example does not show every key: %+v", p)
	}
}
