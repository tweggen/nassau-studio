// Package claudefiles knows the directories that Claude Code reads the hooks and skills of a repository
// from: which files the packages need there, and what is there instead. It writes nothing and executes
// nothing. The entries for the hooks are in another file, see claudesettings.
package claudefiles

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/wiring"
)

const (
	hooksDir  = ".claude/hooks"
	skillsDir = ".claude/skills"

	// attributesName is the file that marks a directory as one of Bahamas. Its other purpose is that a
	// checkout does not change the line ends of a script, which bash could not run then.
	attributesName = ".gitattributes"
	markStart      = "# Written by bahamas from the package "
	markEnd        = ". Do not edit anything in this directory; change the source and run bahamas upgrade."
)

func attributes(name string) []byte { return []byte(markStart + name + markEnd + "\n* text eol=lf\n") }

// File is a file that belongs to Bahamas as a whole. The signature covers bytes, so every byte counts, also
// a line end.
type File struct {
	Path string // relative to the root of the repository, with /
	Data []byte
}

// plan is what some packages need in a repository.
type plan struct {
	files   []File          // sorted
	unknown map[string]bool // files whose content the package does not have
	dirs    []string        // sorted; they belong to Bahamas alone, and no other is in one of them
}

// in returns the files of one of the directories.
func (p plan) in(dir string) (names []string) {
	for _, f := range p.files {
		if strings.HasPrefix(f.Path, dir+"/") {
			names = append(names, f.Path)
		}
	}
	return names
}

// place returns where a repository has a file of a package.
func place(name, file string) string {
	if hook, ok := strings.CutPrefix(file, "hooks/"); ok {
		return path.Join(hooksDir, name, hook)
	}
	return path.Join(".claude", file) // skills/<skill>/<path>
}

func newPlan(packages []*wiring.Package) (plan, error) {
	want := plan{unknown: map[string]bool{}}
	names, skills := map[string]bool{}, map[string]string{} // skills by their lower-case name
	for _, p := range packages {
		if p.Harness != wiring.ClaudeCode {
			return plan{}, fmt.Errorf("the package %q is for the harness %q, and not for %s", p.Name, p.Harness, wiring.ClaudeCode)
		}
		// Without this check, a path could lead to any place.
		if err := p.CheckPlaces(); err != nil {
			return plan{}, err
		}
		if names[p.Name] { // a name has no upper case
			return plan{}, fmt.Errorf("two packages have the name %s", p.Name)
		}
		names[p.Name] = true
		add := func(at string, data []byte, known bool) {
			want.files = append(want.files, File{at, data})
			if !known {
				want.unknown[at] = true
			}
		}
		addDir := func(dir string) {
			want.dirs = append(want.dirs, dir)
			add(path.Join(dir, attributesName), attributes(p.Name), true)
		}

		own := path.Join(hooksDir, p.Name)
		addDir(own)
		data, ok := p.Contents[wiring.FileName]
		add(path.Join(own, wiring.FileName), data, ok)
		add(path.Join(own, wiring.SignatureName), p.Signature, p.Signature != nil)
		for _, skill := range p.Skills() {
			lower := strings.ToLower(skill)
			if other, ok := skills[lower]; ok {
				return plan{}, fmt.Errorf("the packages %s and %s both bring the skill %s", min(other, p.Name), max(other, p.Name), lower)
			}
			skills[lower] = p.Name
			addDir(path.Join(skillsDir, skill))
		}
		for _, name := range p.Files {
			data, ok := p.Contents[name]
			add(place(p.Name, name), data, ok)
		}
	}
	slices.Sort(want.dirs)
	slices.SortFunc(want.files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return want, nil
}

// Files returns every file that a repository needs for the packages, sorted by path. It is an error if two
// packages have the same name or bring the same skill, or if one is not complete.
func Files(packages []*wiring.Package) ([]File, error) {
	want, err := newPlan(packages)
	if err != nil {
		return nil, err
	}
	if unknown := slices.Sorted(maps.Keys(want.unknown)); len(unknown) > 0 {
		return nil, fmt.Errorf("the package does not have what belongs into %s", strings.Join(unknown, ", "))
	}
	return want.files, nil
}

// Compared is a file that is needed, and what is in its place.
type Compared struct {
	File
	Disk  []byte
	Found bool

	unknown bool // the package does not have the content, so Data says nothing
}

// Current reports whether nothing has to be written.
func (c Compared) Current() bool { return c.Found && !c.unknown && bytes.Equal(c.Disk, c.Data) }

// Unused is a directory that Bahamas has written and that no package needs.
type Unused struct {
	Dir     string
	Package string // the one it was written for, or empty if its mark does not say it
}

// Comparison is how a repository differs from what the packages need. Of these, only what is in Files can be
// put right by writing; the rest is for a person, because nothing is ever deleted.
type Comparison struct {
	Files  []Compared // all that are needed, sorted by path
	Extra  []string   // what else is in the directories of Bahamas, except directories
	Unused []Unused
}

// Compare compares a repository with what the packages need. The error is a diag.Problems value if there is
// something that Bahamas must not write over: a symbolic link, a directory without its mark, or anything
// else that is in the way.
//
// A package may lack the content of a file: one from Read if the file is missing in the repository, or one
// without a signature. Such a file is never current, whatever is in its place.
func Compare(repo fs.FS, packages []*wiring.Package) (*Comparison, error) {
	want, err := newPlan(packages)
	if err != nil {
		return nil, err
	}
	r := &reader{fsys: repo}
	found, err := r.find(want)
	if err != nil {
		return nil, err
	}
	c := &Comparison{}
	for _, f := range want.files {
		compared := Compared{File: f, Found: found[f.Path], unknown: want.unknown[f.Path]}
		if compared.Found {
			if compared.Disk, err = fs.ReadFile(repo, f.Path); err != nil {
				return nil, err
			}
		}
		c.Files = append(c.Files, compared)
		delete(found, f.Path)
	}
	c.Extra = slices.Sorted(maps.Keys(found))
	c.Unused, err = r.unused(want.dirs)
	return c, err
}

// Installed is a package as a repository has it.
type Installed struct {
	// Package has the content of every file that is there. It is nil if wiring.toml is missing or has
	// defects.
	Package *wiring.Package

	// Missing has the paths of the files without which the package cannot be verified. If there are any,
	// Verify fails, but that says nothing more.
	Missing []string

	// Defects are those of the content, by the same rules as for a package in a source.
	Defects diag.Problems
}

// Read reads the package with this name back from a repository. The error is like that of Compare.
func Read(repo fs.FS, name string) (*Installed, error) {
	r := &reader{fsys: repo}
	f := &Installed{}
	var defects diag.List
	read := func(have map[string]bool, at string, use func([]byte)) error {
		if !have[at] {
			f.Missing = append(f.Missing, at)
			return nil
		}
		data, err := fs.ReadFile(repo, at)
		if err == nil {
			use(data)
		}
		return err
	}

	// What else is needed is known only after wiring.toml is read. This also checks the name.
	want, err := newPlan([]*wiring.Package{{Harness: wiring.ClaudeCode, Name: name}})
	if err != nil {
		return nil, err
	}
	have, err := r.find(want)
	if err != nil {
		return nil, err
	}
	at := place(name, "hooks/"+wiring.FileName)
	err = read(have, at, func(data []byte) {
		p, err := wiring.Parse(at, data, wiring.ClaudeCode, "")
		if err != nil {
			for _, d := range err.(diag.Problems) {
				defects.Add(d.Pos, "%s", d.Message)
			}
		} else if p.Name != name {
			defects.Add(diag.Pos{File: at}, "is that of the package %s, and not of %s", p.Name, name)
		} else {
			f.Package = p
		}
	})
	if err != nil {
		return nil, err
	}
	var signature []byte
	if err := read(have, place(name, "hooks/"+wiring.SignatureName), func(data []byte) { signature = data }); err != nil {
		return nil, err
	}
	if p := f.Package; p != nil {
		p.Signature = signature
		if want, err = newPlan([]*wiring.Package{p}); err != nil {
			return nil, err
		}
		if have, err = r.find(want); err != nil {
			return nil, err
		}
		for _, file := range p.Files {
			at := place(name, file)
			if err := read(have, at, func(data []byte) { p.Add(file, at, data, &defects) }); err != nil {
				return nil, err
			}
		}
	}
	f.Defects = defects.Problems()
	return f, nil
}

// ReadFile returns the content of a file below .claude, or false if there is none. It is for the settings,
// where the same rule about links applies. The error is like that of Compare.
func ReadFile(repo fs.FS, name string) ([]byte, bool, error) {
	r := &reader{fsys: repo}
	there, err := r.reach(name, false)
	if err == nil {
		err = r.problems.Err()
	}
	if err != nil || !there {
		return nil, false, err
	}
	data, err := fs.ReadFile(repo, name)
	return data, err == nil, err
}
