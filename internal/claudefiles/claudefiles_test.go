package claudefiles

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
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/wiring"
)

func text(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func link(to string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(to), Mode: fs.ModeSymlink | 0o777}
}

func directory() *fstest.MapFile { return &fstest.MapFile{Mode: fs.ModeDir | 0o755} }

// pack returns a valid package with these files, whose content is their name, and a hook for each one in
// hooks/.
func pack(t *testing.T, name string, files ...string) *wiring.Package {
	t.Helper()
	const dir = "claude-code/"
	toml := "format = 0\nname = \"" + name + "\"\nversion = \"1.0.0\"\nfiles = [\"" + strings.Join(files, `", "`) + "\"]\n"
	source := fstest.MapFS{dir + "package.sig": text("signature of " + name + "\n")}
	for _, f := range files {
		source[dir+f] = text(f + "\n")
		if strings.HasPrefix(f, "hooks/") {
			toml += "[[hook]]\nevent = \"SessionStart\"\nrun = \"" + f + "\"\ntimeout = 5\n"
		}
	}
	source[dir+"wiring.toml"] = text(toml)
	packages, err := wiring.Load(source, "source", name)
	if err != nil {
		t.Fatal(err)
	}
	return packages[0]
}

func toolPackage(t *testing.T) *wiring.Package {
	return pack(t, "tool", "hooks/start.sh", "skills/a/SKILL.md", "skills/a/lib/x.py")
}

// install returns a repository that has what the packages need, and other files.
func install(t *testing.T, packages ...*wiring.Package) fstest.MapFS {
	t.Helper()
	files, err := Files(packages)
	if err != nil {
		t.Fatal(err)
	}
	repo := fstest.MapFS{
		"README.md":                        text(""),
		".claude/settings.json":            text("{}"),
		".claude/hooks/own.sh":             text(""),
		".claude/hooks/own/x.sh":           text(""),
		".claude/skills/own/SKILL.md":      text(""),
		".claude/skills/ab/SKILL.md":       text(""), // the name of a directory of Bahamas is the beginning of this one
		".claude/skills/ab/.gitattributes": text("* text\n"),
	}
	for _, f := range files {
		repo[f.Path] = &fstest.MapFile{Data: f.Data}
	}
	return repo
}

const (
	hooks = ".claude/hooks/tool/"
	skill = ".claude/skills/a/"
)

func TestFiles(t *testing.T) {
	const mark = ". Do not edit anything in this directory; change the source and run bahamas upgrade.\n* text eol=lf\n"
	// The order of the packages does not matter.
	files, err := Files([]*wiring.Package{pack(t, "z", "skills/b/SKILL.md"), toolPackage(t)})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		if !strings.HasSuffix(f.Path, "/wiring.toml") {
			got = append(got, f.Path+": "+string(f.Data))
		}
	}
	want := []string{
		hooks + ".gitattributes: # Written by bahamas from the package tool" + mark,
		hooks + "package.sig: signature of tool\n",
		hooks + "start.sh: hooks/start.sh\n",
		".claude/hooks/z/.gitattributes: # Written by bahamas from the package z" + mark,
		".claude/hooks/z/package.sig: signature of z\n",
		skill + ".gitattributes: # Written by bahamas from the package tool" + mark,
		skill + "SKILL.md: skills/a/SKILL.md\n",
		skill + "lib/x.py: skills/a/lib/x.py\n",
		".claude/skills/b/.gitattributes: # Written by bahamas from the package z" + mark,
		".claude/skills/b/SKILL.md: skills/b/SKILL.md\n",
	}
	if !slices.Equal(got, want) || len(files) != len(want)+2 {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, ""), strings.Join(want, ""))
	}
	if files, err := Files(nil); err != nil || len(files) != 0 {
		t.Errorf("no package needs %d files, %v", len(files), err)
	}
}

func TestPackagesThatCannotBeWritten(t *testing.T) {
	good := func(change func(*wiring.Package)) []*wiring.Package {
		p := toolPackage(t)
		change(p)
		return []*wiring.Package{p}
	}
	// A file with this path, as if nobody had checked it.
	path := func(name string) []*wiring.Package {
		return good(func(p *wiring.Package) {
			p.Files = append(p.Files, name)
			p.Contents[name] = []byte("x")
		})
	}
	tests := []struct {
		name     string
		packages []*wiring.Package
		want     string
	}{
		{"same name", []*wiring.Package{toolPackage(t), pack(t, "tool", "hooks/other.sh")}, "two packages have the name tool"},
		{"same skill", []*wiring.Package{toolPackage(t), pack(t, "other", "skills/a/SKILL.md")}, "the packages other and tool both bring the skill a"},
		{"same skill in another spelling", []*wiring.Package{pack(t, "other", "skills/A/SKILL.md"), toolPackage(t)}, "the packages other and tool both bring the skill a"},
		{"other harness", good(func(p *wiring.Package) { p.Harness = "codex" }), `is for the harness "codex"`},
		{"not signed", good(func(p *wiring.Package) { p.Signature = nil }), "does not have what belongs into " + hooks + "package.sig"},
		{"file without content", good(func(p *wiring.Package) { delete(p.Contents, "hooks/start.sh") }), "does not have what belongs into " + hooks + "start.sh"},
		{"no name", good(func(p *wiring.Package) { p.Name = "" }), `cannot have the name ""`},
		{"name leads up", good(func(p *wiring.Package) { p.Name = "../.." }), `cannot have the name "../.."`},
		{"name with a directory", good(func(p *wiring.Package) { p.Name = "a/b" }), `cannot have the name "a/b"`},
		{"other program", good(func(p *wiring.Package) { p.Hooks[0].Run = "hooks/x; y" }), `runs "hooks/x; y"`},
	}
	for _, name := range []string{
		"hooks/../x", "hooks/../../../x", "skills/../x/y", "skills/a/../../../x", "skills/a/..", "/etc/x", "../x", "x", "hooks/a/b",
		`hooks/..\..\x`, `skills/a/..\..\x`, "hooks/c:x", ".git/hooks/x", "skills/.git/x", "hooks/wiring.toml", "hooks/.gitattributes", "",
	} {
		tests = append(tests, struct {
			name     string
			packages []*wiring.Package
			want     string
		}{"path " + name, path(name), "names the file"})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if files, err := Files(tt.packages); err == nil || !strings.Contains(err.Error(), tt.want) || files != nil {
				t.Errorf("%d files, error %v, want %q", len(files), err, tt.want)
			}
		})
	}
}

// A test of Compare has one or two packages, and changes the repository that has them.
func TestCompare(t *testing.T) {
	replace := func(name string, f *fstest.MapFile) func(fstest.MapFS) {
		return func(m fstest.MapFS) { m[name] = f }
	}
	remove := func(dir string) func(fstest.MapFS) {
		return func(m fstest.MapFS) {
			maps.DeleteFunc(m, func(name string, _ *fstest.MapFile) bool { return strings.HasPrefix(name, dir) })
		}
	}
	instead := func(dir string, f *fstest.MapFile) func(fstest.MapFS) {
		return func(m fstest.MapFS) {
			remove(dir + "/")(m)
			m[dir] = f
		}
	}
	const noMark = ": exists, but its .gitattributes does not say that bahamas has written it"
	mark := text(string(attributes("old")))

	for _, tt := range []struct {
		name   string
		change func(fstest.MapFS)
		want   []string // what is not current, or the beginnings of the error
	}{
		{"current", func(fstest.MapFS) {}, nil},
		{"missing file", remove(hooks + "start.sh"), []string{"missing " + hooks + "start.sh"}},
		{"missing file deeper", remove(skill + "lib/x.py"), []string{"missing " + skill + "lib/x.py"}},
		{"missing signature", remove(hooks + "package.sig"), []string{"missing " + hooks + "package.sig"}},
		{"missing skill", remove(skill), []string{"missing " + skill + ".gitattributes", "missing " + skill + "SKILL.md", "missing " + skill + "lib/x.py"}},
		{"nothing there", remove(".claude"), []string{
			"missing " + hooks + ".gitattributes", "missing " + hooks + "package.sig", "missing " + hooks + "start.sh", "missing " + hooks + "wiring.toml",
			"missing " + skill + ".gitattributes", "missing " + skill + "SKILL.md", "missing " + skill + "lib/x.py"}},
		{"empty directory", instead(".claude/skills/a", directory()), []string{"missing " + skill + ".gitattributes", "missing " + skill + "SKILL.md", "missing " + skill + "lib/x.py"}},
		{"empty directories in it", func(m fstest.MapFS) {
			remove(skill)(m)
			m[skill+"lib/more"] = directory()
		}, []string{"missing " + skill + ".gitattributes", "missing " + skill + "SKILL.md", "missing " + skill + "lib/x.py"}},
		{"other bytes", replace(hooks+"start.sh", text("x")), []string{"different " + hooks + "start.sh"}},
		{"only the line ends", replace(hooks+"start.sh", text("hooks/start.sh\r\n")), []string{"different " + hooks + "start.sh"}},
		{"no line end", replace(hooks+"start.sh", text("hooks/start.sh")), []string{"different " + hooks + "start.sh"}},
		{"mark of another package", replace(skill+".gitattributes", mark), []string{"different " + skill + ".gitattributes"}},
		{"mark with CRLF", replace(skill+".gitattributes", text(strings.ReplaceAll(string(attributes("tool")), "\n", "\r\n"))), []string{"different " + skill + ".gitattributes"}},
		{"only the mark of an older version", replace(skill+".gitattributes", text(markStart+"tool, and more")), []string{"different " + skill + ".gitattributes"}},

		{"file too many", replace(hooks+"more.sh", text("")), []string{"extra " + hooks + "more.sh"}},
		{"file too many, deeper", replace(skill+"lib/new/.x", text("")), []string{"extra " + skill + "lib/new/.x"}},
		{"second mark", replace(skill+"lib/.gitattributes", text("")), []string{"extra " + skill + "lib/.gitattributes"}},
		{"link too many", replace(skill+"lib/link", link("../../own")), []string{"extra " + skill + "lib/link"}},
		{"pipe too many", replace(hooks+"pipe", &fstest.MapFile{Mode: fs.ModeNamedPipe}), []string{"extra " + hooks + "pipe"}},
		{"empty directory too many", replace(skill+"lib/empty", directory()), nil},
		{"same name in another directory", replace(skill+"X.py", text("")), []string{"extra " + skill + "X.py"}},

		{"unused hooks", replace(".claude/hooks/old/.gitattributes", mark), []string{"unused .claude/hooks/old of old"}},
		{"unused skill", func(m fstest.MapFS) {
			m[".claude/skills/z/.gitattributes"] = mark
			m[".claude/skills/z/SKILL.md"] = text("")
		}, []string{"unused .claude/skills/z of old"}},
		{"mark without a name", replace(".claude/skills/z/.gitattributes", text(markStart+"\x1b.")), []string{"unused .claude/skills/z of "}},
		{"mark on another line", replace(".claude/skills/z/.gitattributes", text("\n"+markStart+"old.")), nil},
		{"mark in another file", replace(".claude/skills/z/SKILL.md", mark), nil},
		{"mark deeper", replace(".claude/skills/z/y/.gitattributes", mark), nil},
		{"mark elsewhere", replace(".claude/agents/z/.gitattributes", mark), nil},
		{"mark is a link", replace(".claude/skills/z/.gitattributes", link("../a/.gitattributes")), nil},
		{"link to a directory with the mark", replace(".claude/skills/z", link("a")), nil},

		{"no mark", remove(hooks + ".gitattributes"), []string{"error .claude/hooks/tool" + noMark}},
		{"other attributes", replace(skill+".gitattributes", text("* text eol=lf\n")), []string{"error .claude/skills/a" + noMark}},
		{"no mark twice", func(m fstest.MapFS) {
			delete(m, hooks+".gitattributes")
			delete(m, skill+".gitattributes")
		}, []string{"error .claude/hooks/tool" + noMark, "error .claude/skills/a" + noMark}},
		{"no mark and only another file", func(m fstest.MapFS) {
			remove(skill)(m)
			m[skill+"lib/other"] = text("")
		}, []string{"error .claude/skills/a" + noMark}},

		{".claude is a link", instead(".claude", link("other")), []string{"error .claude: is a symbolic link"}},
		{"all hooks are a link", instead(".claude/hooks", link("../other")), []string{"error .claude/hooks: is a symbolic link"}},
		{"all skills are a link", instead(".claude/skills", link("../other")), []string{"error .claude/skills: is a symbolic link"}},
		{"directory is a link", instead(".claude/hooks/tool", link("own")), []string{"error .claude/hooks/tool: is a symbolic link"}},
		{"directory in it is a link", instead(".claude/skills/a/lib", link("../own")), []string{"error .claude/skills/a/lib: is a symbolic link"}},
		{"file is a link", replace(hooks+"start.sh", link("../own.sh")), []string{"error " + hooks + "start.sh: is a symbolic link"}},
		{"mark is a link in use", replace(hooks+".gitattributes", link("../own.sh")), []string{"error " + hooks + ".gitattributes: is a symbolic link"}},
		{"signature is a link", replace(hooks+"package.sig", link("nowhere")), []string{"error " + hooks + "package.sig: is a symbolic link"}},
		{"file in the way", instead(".claude/hooks/tool", text("")), []string{"error .claude/hooks/tool: is in the way, because it is not a directory"}},
		{"file in the way, deeper", instead(".claude/skills/a/lib", text("")), []string{"error .claude/skills/a/lib: is in the way, because it is not a directory"}},
		{".claude is a file", instead(".claude", text("")), []string{"error .claude: is in the way"}},
		{"directory in the way", replace(hooks+"start.sh", directory()), []string{"error " + hooks + "start.sh: is in the way, because it is not a regular file"}},
		{"pipe in the way", replace(hooks+"start.sh", &fstest.MapFile{Mode: fs.ModeNamedPipe}), []string{"error " + hooks + "start.sh: is in the way"}},
		{"other spelling of the directory", replace(".claude/skills/A/x", text("")), []string{"error .claude/skills/A: differs from .claude/skills/a only in upper and lower case"}},
		{"other spelling of a file", func(m fstest.MapFS) {
			m[hooks+"Start.sh"] = m[hooks+"start.sh"]
			delete(m, hooks+"start.sh")
		}, []string{"error " + hooks + "Start.sh: differs from " + hooks + "start.sh only in upper and lower case"}},
		{"other spelling beside the right one", replace(hooks+"Start.sh", text("")), []string{"error " + hooks + "Start.sh: differs from " + hooks + "start.sh only"}},
		{"other spelling deeper", replace(skill+"lib/X.py", text("")), []string{"error " + skill + "lib/X.py: differs from " + skill + "lib/x.py only"}},
		{"other spelling of a directory in it", func(m fstest.MapFS) {
			delete(m, skill+"lib/x.py")
			m[skill+"Lib/X.py"] = text("")
		}, []string{"error " + skill + "Lib: differs from " + skill + "lib only"}},
		{"other spelling of an empty directory", func(m fstest.MapFS) {
			remove(skill)(m)
			m[skill+"Lib"] = directory()
		}, []string{"error " + skill + "Lib: differs from " + skill + "lib only"}},
		{"other spelling twice", func(m fstest.MapFS) {
			m[hooks+"START.sh"] = text("")
			m[skill+"skill.md"] = text("")
		}, []string{"error " + hooks + "START.sh: differs from ", "error " + skill + "skill.md: differs from "}},
		{"other spelling in a directory of somebody else", func(m fstest.MapFS) {
			remove(skill)(m)
			m[skill+"skill.md"] = text("")
		}, []string{"error .claude/skills/a" + noMark}},
		{"other spelling of .claude", replace(".Claude/x", text("")), []string{"error .Claude: differs from .claude only"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := toolPackage(t)
			repo := install(t, p)
			tt.change(repo)
			checkCompare(t, repo, []*wiring.Package{p}, tt.want)
		})
	}
}

func checkCompare(t *testing.T, repo fs.FS, packages []*wiring.Package, want []string) {
	t.Helper()
	c, err := Compare(repo, packages)
	var got []string
	if err != nil {
		var problems diag.Problems
		if !errors.As(err, &problems) || c != nil {
			t.Fatal(c, err)
		}
		for i, p := range problems {
			got = append(got, "error "+p.Error())
			if i < len(want) && strings.HasPrefix(got[i], want[i]) {
				got[i] = want[i]
			}
		}
	} else {
		for _, f := range c.Files {
			switch {
			case !f.Found:
				got = append(got, "missing "+f.Path)
			case !f.Current():
				got = append(got, "different "+f.Path)
			}
			if f.Current() && (!f.Found || string(f.Disk) != string(f.Data)) {
				t.Errorf("%s is current", f.Path)
			}
		}
		for _, name := range c.Extra {
			got = append(got, "extra "+name)
		}
		for _, u := range c.Unused {
			got = append(got, "unused "+u.Dir+" of "+u.Package)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// Where no package needs a file, only what Bahamas has left there counts.
func TestCompareWithout(t *testing.T) {
	p := toolPackage(t)
	repo := install(t, p)
	checkCompare(t, repo, nil, []string{"unused .claude/hooks/tool of tool", "unused .claude/skills/a of tool"})
	checkCompare(t, repo, []*wiring.Package{pack(t, "tool", "hooks/start.sh")}, []string{"different " + hooks + "wiring.toml", "unused .claude/skills/a of tool"})
	checkCompare(t, fstest.MapFS{}, nil, nil)
	checkCompare(t, fstest.MapFS{".claude": link("x")}, nil, nil)

	// A package without skills does not look at what the skills of others are.
	repo = install(t, pack(t, "tool", "hooks/start.sh"))
	maps.DeleteFunc(repo, func(name string, _ *fstest.MapFile) bool { return strings.HasPrefix(name, ".claude/skills/") })
	repo[".claude/skills"] = link("../other")
	checkCompare(t, repo, []*wiring.Package{pack(t, "tool", "hooks/start.sh")}, nil)
}

// What a package does not have cannot be current, not even if it is empty.
func TestCompareUnknown(t *testing.T) {
	p := toolPackage(t)
	repo := install(t, p)
	repo[hooks+"package.sig"], repo[hooks+"start.sh"] = text(""), text("")
	p.Signature = nil
	delete(p.Contents, "hooks/start.sh")
	checkCompare(t, repo, []*wiring.Package{p}, []string{"different " + hooks + "package.sig", "different " + hooks + "start.sh"})
}

func TestRead(t *testing.T) {
	signer := sshsigtest.New()
	key, err := sshsig.ParseKey(signer.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	p := toolPackage(t)
	p.Signature = signer.Sign(wiring.Namespace, p.Text())
	toml := string(p.Contents["wiring.toml"])
	remove := func(names ...string) func(fstest.MapFS) {
		return func(m fstest.MapFS) {
			for _, name := range names {
				delete(m, name)
			}
		}
	}
	for _, tt := range []struct {
		name    string
		change  func(fstest.MapFS)
		none    bool // there is no package
		missing []string
		defects []string
		verify  string // the beginning of the error
	}{
		{name: "complete", change: func(fstest.MapFS) {}},
		{name: "missing hook", change: remove(hooks + "start.sh"), missing: []string{hooks + "start.sh"}, verify: "does not fit"},
		{name: "missing files of a skill", change: remove(skill+"SKILL.md", skill+"lib/x.py"), missing: []string{skill + "SKILL.md", skill + "lib/x.py"}, verify: "does not fit"},
		{name: "missing skill", change: remove(skill+"SKILL.md", skill+"lib/x.py", skill+".gitattributes"), missing: []string{skill + "SKILL.md", skill + "lib/x.py"}, verify: "does not fit"},
		{name: "missing signature", change: remove(hooks + "package.sig"), missing: []string{hooks + "package.sig"}, verify: "is missing"},
		{name: "missing wiring.toml", change: remove(hooks + "wiring.toml"), none: true, missing: []string{hooks + "wiring.toml"}},
		{name: "all is missing", change: func(m fstest.MapFS) { clear(m) }, none: true, missing: []string{hooks + "wiring.toml", hooks + "package.sig"}},
		{name: "changed hook", change: func(m fstest.MapFS) { m[hooks+"start.sh"] = text("x\n") }, verify: "does not fit"},
		{name: "changed skill", change: func(m fstest.MapFS) { m[skill+"lib/x.py"] = text("x\n") }, verify: "does not fit"},
		{name: "CRLF", change: func(m fstest.MapFS) { m[skill+"SKILL.md"] = text("a\nb\r\n") }, defects: []string{skill + "SKILL.md:2: contains a carriage return"}, verify: "does not fit"},
		{name: "byte order mark", change: func(m fstest.MapFS) { m[hooks+"start.sh"] = text("\ufeffx") }, defects: []string{hooks + "start.sh:1: starts with a byte order mark"}, verify: "does not fit"},
		{name: "no UTF-8", change: func(m fstest.MapFS) { m[hooks+"start.sh"] = text("\xff") }, defects: []string{hooks + "start.sh:1: is not valid UTF-8"}, verify: "does not fit"},
		{name: "hidden text", change: func(m fstest.MapFS) { m[hooks+"start.sh"] = text("\u202e") }, defects: []string{hooks + "start.sh:1: contains the character U+202E"}, verify: "does not fit"},
		{name: "CRLF in wiring.toml", change: func(m fstest.MapFS) { m[hooks+"wiring.toml"] = text(strings.ReplaceAll(toml, "\n", "\r\n")) }, none: true, defects: []string{hooks + "wiring.toml:1: contains a carriage return"}},
		{name: "defect in wiring.toml", change: func(m fstest.MapFS) { m[hooks+"wiring.toml"] = text(strings.Replace(toml, "1.0.0", "1", 1)) }, none: true, defects: []string{hooks + "wiring.toml:3: version must be"}},
		{name: "wiring.toml leads elsewhere", change: func(m fstest.MapFS) {
			m[hooks+"wiring.toml"] = text(strings.Replace(toml, "skills/a/lib/x.py", "skills/a/../../../README.md", 1))
		}, none: true, defects: []string{hooks + "wiring.toml:4: files names"}},
		{name: "another package", change: func(m fstest.MapFS) { m[hooks+"wiring.toml"] = text(strings.Replace(toml, `"tool"`, `"other"`, 1)) }, none: true, defects: []string{hooks + "wiring.toml: is that of the package other, and not of tool"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := install(t, p)
			tt.change(repo)
			got, err := Read(repo, "tool")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Missing, tt.missing) {
				t.Errorf("missing are %q, want %q", got.Missing, tt.missing)
			}
			if len(got.Defects) != len(tt.defects) {
				t.Fatalf("the defects are\n%v\nwant %q", got.Defects, tt.defects)
			}
			for i, d := range got.Defects {
				if !strings.HasPrefix(d.Error(), tt.defects[i]) {
					t.Errorf("a defect is %s, want %s", d, tt.defects[i])
				}
			}
			if (got.Package == nil) != tt.none {
				t.Fatalf("the package is %v", got.Package)
			}
			if tt.none {
				return
			}
			err = got.Package.Verify(key)
			if tt.verify == "" && (err != nil || !reflect.DeepEqual(got.Package, p)) || tt.verify != "" && (err == nil || !strings.HasPrefix(err.Error(), tt.verify)) {
				t.Errorf("Verify returns %v, want %q; the package is\n%+v\nwant\n%+v", err, tt.verify, got.Package, p)
			}
			// What is missing also shows in a comparison with the package itself.
			var want []string
			for _, name := range tt.missing {
				want = append(want, "missing "+name)
			}
			if tt.name == "missing skill" {
				want = append([]string{"missing " + skill + ".gitattributes"}, want...)
			}
			checkCompare(t, repo, []*wiring.Package{got.Package}, want)
		})
	}
}

func TestReadStops(t *testing.T) {
	for name, change := range map[string]func(fstest.MapFS){
		".claude/hooks/tool: exists, but its .gitattributes":   func(m fstest.MapFS) { delete(m, hooks+".gitattributes") },
		".claude/skills/a: exists, but its .gitattributes":     func(m fstest.MapFS) { delete(m, skill+".gitattributes") },
		hooks + "wiring.toml: is a symbolic link":              func(m fstest.MapFS) { m[hooks+"wiring.toml"] = link("x") },
		hooks + "package.sig: is a symbolic link":              func(m fstest.MapFS) { m[hooks+"package.sig"] = link("x") },
		hooks + "start.sh: is a symbolic link":                 func(m fstest.MapFS) { m[hooks+"start.sh"] = link("x") },
		hooks + "START.sh: differs from " + hooks + "start.sh": func(m fstest.MapFS) { m[hooks+"START.sh"] = text("") },
		skill + "lib/x.py: is a symbolic link":                 func(m fstest.MapFS) { m[skill+"lib/x.py"] = link("x") },
		skill + "SKILL.md: is in the way, because it is not a": func(m fstest.MapFS) { m[skill+"SKILL.md"] = directory() },
	} {
		repo := install(t, toolPackage(t))
		change(repo)
		if p, err := Read(repo, "tool"); p != nil || err == nil || !strings.HasPrefix(err.Error(), name) {
			t.Errorf("got %v, want %q", err, name)
		}
	}
	for _, name := range []string{"", "..", "../..", "a/b", "Tool", "."} {
		if _, err := Read(fstest.MapFS{}, name); err == nil || !strings.Contains(err.Error(), "cannot have the name") {
			t.Errorf("the name %q: %v", name, err)
		}
	}
}

func TestReadFile(t *testing.T) {
	const name = ".claude/settings.json"
	for _, tt := range []struct {
		repo fstest.MapFS
		want string // the content or the beginning of the error
	}{
		{fstest.MapFS{name: text("{}")}, "{}"},
		{fstest.MapFS{}, ""},
		{fstest.MapFS{".claude/x": text("")}, ""},
		{fstest.MapFS{name: link("x")}, name + ": is a symbolic link"},
		{fstest.MapFS{".claude": link("x")}, ".claude: is a symbolic link"},
		{fstest.MapFS{name + "/x": text("")}, name + ": is in the way, because it is not a regular file"},
		{fstest.MapFS{".claude/Settings.json": text("")}, ".claude/Settings.json: differs from " + name},
	} {
		data, found, err := ReadFile(tt.repo, name)
		got := string(data)
		if err != nil {
			got = err.Error()
		}
		if !strings.HasPrefix(got, tt.want) || (got == "") != (tt.want == "") || found != (err == nil && got != "") {
			t.Errorf("got %q, %t, want %q", got, found, tt.want)
		}
	}
}

// The other tests use a file system in memory. This one shows that a real one gives the same.
func TestDisk(t *testing.T) {
	p := toolPackage(t)
	packages := []*wiring.Package{p}
	files, err := Files(packages)
	if err != nil {
		t.Fatal(err)
	}
	var write []target.File
	for _, f := range files {
		write = append(write, target.File{Path: f.Path, Want: string(f.Data)})
	}
	empty := t.TempDir()
	if err := target.Write(empty, write); err != nil {
		t.Fatal(err)
	}
	checkCompare(t, os.DirFS(empty), packages, nil)

	root := t.TempDir()
	if err := os.CopyFS(root, install(t, p)); err != nil {
		t.Fatal(err)
	}
	repo := os.DirFS(root)
	at := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	checkCompare(t, repo, packages, nil)
	if got, err := Read(repo, "tool"); err != nil || !reflect.DeepEqual(got, &Installed{Package: p}) {
		t.Errorf("got %+v, %v", got, err)
	}
	do(os.WriteFile(at(hooks+"start.sh"), []byte("hooks/start.sh\r\n"), 0o644))
	do(os.WriteFile(at(skill+"more"), nil, 0o644))
	do(os.Remove(at(skill + "lib/x.py")))
	checkCompare(t, repo, packages, []string{"different " + hooks + "start.sh", "missing " + skill + "lib/x.py", "extra " + skill + "more"})

	if err := os.Symlink("SKILL.md", at(skill+"link")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	do(os.Symlink("../a", at(".claude/skills/other")))
	checkCompare(t, repo, packages, []string{"different " + hooks + "start.sh", "missing " + skill + "lib/x.py", "extra " + skill + "link", "extra " + skill + "more"})
	do(os.Rename(at(".claude/hooks/tool"), at("moved")))
	do(os.Symlink("../../moved", at(".claude/hooks/tool")))
	checkCompare(t, repo, packages, []string{"error .claude/hooks/tool: is a symbolic link"})
	do(os.Rename(at(".claude"), at("all")))
	do(os.Symlink("all", at(".claude")))
	checkCompare(t, repo, packages, []string{"error .claude: is a symbolic link"})
	if _, err := Read(repo, "tool"); err == nil || !strings.HasPrefix(err.Error(), ".claude: is a symbolic link") {
		t.Error(err)
	}
	if _, _, err := ReadFile(repo, ".claude/settings.json"); err == nil || !strings.HasPrefix(err.Error(), ".claude: is a symbolic link") {
		t.Error(err)
	}
}
