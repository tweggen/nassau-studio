package wiring

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"go.nassau-records.de/bahamas/internal/diag"
)

// Load reads all packages beside the adapter.toml in fsys. dir is how errors name that directory,
// and adapter is the name of the adapter, or empty if it is not known. The error is a diag.Problems
// value if the files could be read but have defects.
func Load(fsys fs.FS, dir, adapter string) ([]*Package, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var packages []*Package
	var problems diag.List
	for _, e := range entries {
		name, pos := e.Name(), diag.Pos{File: path.Join(dir, e.Name())}
		if !slices.Contains(Harnesses, name) {
			if found, err := hasWiring(fsys, e); err != nil {
				return nil, err
			} else if found {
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
			return nil, err
		}
		l := loader{sub, pos.File, &problems}
		p, err := l.load(name, adapter)
		if err != nil {
			return nil, err
		}
		packages = append(packages, p)
	}
	if err := problems.Err(); err != nil {
		return nil, err
	}
	return packages, nil
}

// hasWiring reports whether e is a directory, or a link to one, with a wiring.toml.
func hasWiring(fsys fs.FS, e fs.DirEntry) (bool, error) {
	link := e.Type()&fs.ModeSymlink != 0
	if !e.IsDir() && !link {
		return false, nil
	}
	_, err := fs.Lstat(fsys, path.Join(e.Name(), FileName))
	if link || errors.Is(err, fs.ErrNotExist) {
		return err == nil, nil // A link can lead anywhere, also to a file.
	}
	return err == nil, err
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
		if err != nil || e.IsDir() {
			return err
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
	data, err := l.read(FileName)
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
		data, err := l.read(name)
		if err != nil {
			return nil, err
		}
		if bytes.HasPrefix(data, []byte("\ufeff")) {
			l.problems.Add(diag.Pos{File: path.Join(l.dir, name), Line: 1}, "starts with a byte order mark, which a shell cannot read")
		}
		p.Contents[name] = data
	}
	for _, name := range slices.Sorted(maps.Keys(regular)) {
		switch {
		case !regular[name] || name == FileName || slices.Contains(p.Files, name):
		case name == SignatureName:
			if p.Signature, err = fs.ReadFile(l.fsys, name); err != nil {
				return nil, err
			}
		default:
			l.problems.Add(diag.Pos{File: path.Join(l.dir, name)}, "is not in files of %s", FileName)
		}
	}
	return p, nil
}

// read reads a file that is signed. It has to be the same text on every system.
func (l loader) read(name string) ([]byte, error) {
	data, err := fs.ReadFile(l.fsys, name)
	if err != nil {
		return nil, err
	}
	bad := func(at int, message string) {
		if at >= 0 {
			line := 1 + bytes.Count(data[:at], []byte("\n"))
			l.problems.Add(diag.Pos{File: path.Join(l.dir, name), Line: line}, "%s", message)
		}
	}
	bad(bytes.IndexByte(data, 0), "contains a NUL character, so it is no text")
	bad(bytes.IndexByte(data, '\r'), "contains a carriage return; lines have to end with LF alone")
	bad(invalid(data), "is not valid UTF-8")
	return data, nil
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
