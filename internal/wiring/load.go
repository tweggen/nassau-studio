package wiring

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
)

const misleading = "contains the character %U, which can hide something from a reader"

// Load reads all packages beside the adapter.toml in fsys. dir is how errors name that directory,
// and adapter is the name of the adapter, or empty if it is not known. The error is a diag.Problems
// value if the files could be read but have defects. Then the result has the packages without any, so
// that their signatures can be checked in the same run.
func Load(fsys fs.FS, dir, adapter string) ([]*Package, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	var packages []*Package
	var problems diag.List
	for _, e := range entries {
		name, pos := e.Name(), diag.Pos{File: path.Join(dir, e.Name())}
		if !slices.Contains(Harnesses, name) {
			// What cannot be read is nothing that somebody meant as a package.
			if _, err := fs.Lstat(fsys, path.Join(name, FileName)); err == nil {
				problems.Add(pos, "has a %s, but is not named after a harness; there are %s", FileName, strings.Join(Harnesses, ", "))
			}
			continue
		}
		if !e.IsDir() {
			problems.Add(pos, "%s", irregular(e, "directory"))
			continue
		}
		sub, err := fs.Sub(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", pos.File, err)
		}
		l := loader{sub, pos.File, &problems}
		before := len(problems.Problems())
		p, err := l.load(name, adapter)
		if err != nil {
			return nil, err
		}
		if len(problems.Problems()) == before {
			packages = append(packages, p)
		}
	}
	return packages, problems.Err()
}

func irregular(e fs.DirEntry, want string) string {
	if e.Type()&fs.ModeSymlink != 0 {
		return "is a symbolic link, which a package cannot have"
	}
	return "is not a " + want
}

// loader reads the package in fsys.
type loader struct {
	fsys     fs.FS
	dir      string
	problems *diag.List
}

func (l loader) load(harness, adapter string) (*Package, error) {
	regular := map[string]bool{} // for each file, whether it is one that can be read
	err := fs.WalkDir(l.fsys, ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("%s: %w", path.Join(l.dir, name), err)
		}
		if e.IsDir() {
			return nil
		}
		regular[name] = e.Type().IsRegular()
		if !regular[name] {
			l.problems.Add(diag.Pos{File: path.Join(l.dir, name)}, "%s", irregular(e, "regular file"))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	if _, ok := regular[FileName]; !ok {
		l.problems.Add(diag.Pos{File: l.dir}, "has no %s", FileName)
	}
	if !regular[FileName] {
		return nil, nil
	}
	data, err := l.readFile(FileName)
	if err != nil {
		return nil, err
	}
	p, r := parse(path.Join(l.dir, FileName), data, harness, adapter, l.problems)
	if p == nil {
		return nil, nil
	}
	for _, name := range p.Files {
		if _, ok := regular[name]; !ok && checkFile(name) == nil {
			r.bad("files", "names %s, which does not exist", name)
		}
		if !regular[name] {
			continue
		}
		data, err := l.readFile(name)
		if err != nil {
			return nil, err
		}
		p.Add(name, path.Join(l.dir, name), data, l.problems)
	}
	for _, name := range slices.Sorted(maps.Keys(regular)) {
		switch {
		case !regular[name] || name == FileName || slices.Contains(p.Files, name):
		case name == SignatureName:
			if p.Signature, err = l.readFile(name); err != nil {
				return nil, err
			}
		default:
			l.problems.Add(diag.Pos{File: path.Join(l.dir, name)}, "is not in files of %s", FileName)
		}
	}
	return p, nil
}

func (l loader) readFile(name string) ([]byte, error) {
	data, err := fs.ReadFile(l.fsys, name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path.Join(l.dir, name), err)
	}
	return data, nil
}

// Add takes the content of one of Files and reports its defects. file is where it was read, which does not
// have to be a directory of an adapter.
func (p *Package) Add(name, file string, data []byte, problems *diag.List) {
	checkText(file, data, problems)
	if bytes.HasPrefix(data, []byte("\ufeff")) {
		problems.Add(diag.Pos{File: file, Line: 1}, "starts with a byte order mark, which not every program can read")
	}
	p.Contents[name] = data
}

// checkText checks a file that is signed. It has to be the same text on every system, and whoever signs
// it has to see all of it.
func checkText(file string, data []byte, problems *diag.List) {
	bad := func(at int, message string) {
		if at >= 0 {
			line := 1 + bytes.Count(data[:at], []byte("\n"))
			problems.Add(diag.Pos{File: file, Line: line}, "%s", message)
		}
	}
	bad(bytes.IndexByte(data, '\r'), "contains a carriage return; lines have to end with LF alone")
	if at := bytes.IndexFunc(data, func(r rune) bool { return r != '\r' && syntax.Misleads(r) }); at >= 0 {
		r, _ := utf8.DecodeRune(data[at:])
		bad(at, fmt.Sprintf(misleading, r))
	}
	bad(invalid(data), "is not valid UTF-8")
}

// invalid returns the place of the first byte that is not UTF-8, or -1.
func invalid(data []byte) int {
	for i := 0; i < len(data); {
		r, n := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && n == 1 {
			return i
		}
		i += n
	}
	return -1
}
