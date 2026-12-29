package claudefiles

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
)

// reader looks at a repository. It follows no link: one could lead out of the repository, or hide what a
// directory contains.
type reader struct {
	fsys     fs.FS
	problems diag.List // about what is in the way
}

// find returns the paths of everything in the directories of the plan that is no directory itself.
func (r *reader) find(want plan) (map[string]bool, error) {
	found := map[string]bool{}
	for _, dir := range want.dirs {
		if err := r.findIn(dir, want.in(dir), found); err != nil {
			return nil, err
		}
	}
	return found, r.problems.Err()
}

func (r *reader) findIn(dir string, needed []string, found map[string]bool) error {
	if there, err := r.reach(dir, true); err != nil || !there {
		return err
	}
	types := map[string]fs.FileMode{}
	var all, names []string // names has no directories
	err := fs.WalkDir(r.fsys, dir, func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		types[name] = e.Type()
		all = append(all, name)
		if !e.IsDir() {
			names = append(names, name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, file := range needed {
		for name := file; name != dir; name = path.Dir(name) {
			if t, ok := types[name]; ok && !r.fits(name, t, name != file) {
				return nil
			}
		}
	}
	if len(names) > 0 { // Git does not know empty directories, so nobody has put anything into them
		if _, ours, err := r.mark(dir); err != nil {
			return err
		} else if !ours {
			r.problems.Add(diag.Pos{File: dir}, "exists, but its %s does not say that bahamas has written it, so it can be somebody else's. If it is not needed, delete it", attributesName)
			return nil
		}
	}
	for _, file := range needed {
		for name := file; name != dir; name = path.Dir(name) {
			for _, other := range all {
				if path.Dir(other) == path.Dir(name) {
					r.spelled(other, name)
				}
			}
		}
	}
	for _, name := range names {
		found[name] = true
	}
	return nil
}

// reach reports whether a file or directory exists, and whether it can be used if it does. It lists the
// directories on the way, because the names there show links and how they are really spelled.
func (r *reader) reach(name string, isDir bool) (bool, error) {
	parent := "."
	for part := range strings.SplitSeq(name, "/") {
		entries, err := fs.ReadDir(r.fsys, parent)
		if err != nil {
			return false, err
		}
		at := path.Join(parent, part)
		there := false
		for _, e := range entries {
			if e.Name() == part {
				if there = r.fits(at, e.Type(), isDir || at != name); !there {
					return false, nil
				}
			} else if !r.spelled(path.Join(parent, e.Name()), at) {
				return false, nil
			}
		}
		if !there {
			return false, nil
		}
		parent = at
	}
	return true, nil
}

// spelled reports whether two paths are the same or different on every system. Where upper and lower case do
// not count, writing to the one that is needed would change the other and keep its name.
func (r *reader) spelled(name, needed string) bool {
	if name == needed || !strings.EqualFold(name, needed) {
		return true
	}
	r.problems.Add(diag.Pos{File: name}, "differs from %s only in upper and lower case, and some systems take both for the same; rename or delete it", needed)
	return false
}

// fits reports whether something of this type can be where a directory or a file is needed.
func (r *reader) fits(name string, t fs.FileMode, isDir bool) bool {
	pos := diag.Pos{File: name}
	switch {
	case t&fs.ModeSymlink != 0:
		r.problems.Add(pos, "is a symbolic link, which bahamas does not follow here; remove it")
	case isDir && !t.IsDir():
		r.problems.Add(pos, "is in the way, because it is not a directory; remove it")
	case !isDir && !t.IsRegular():
		r.problems.Add(pos, "is in the way, because it is not a regular file; remove it")
	default:
		return true
	}
	return false
}

// mark reports whether Bahamas has written a directory, and for which package.
func (r *reader) mark(dir string) (name string, ours bool, err error) {
	entries, err := fs.ReadDir(r.fsys, dir)
	if err != nil {
		return "", false, err
	}
	if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == attributesName && e.Type().IsRegular() }) {
		return "", false, nil
	}
	data, err := fs.ReadFile(r.fsys, path.Join(dir, attributesName))
	if err != nil {
		return "", false, err
	}
	line, _, _ := strings.Cut(string(data), "\n")
	rest, ours := strings.CutPrefix(line, markStart)
	if name, _, _ = strings.Cut(rest, "."); !syntax.IsWord(name) {
		name = ""
	}
	return name, ours, nil
}

// unused returns the directories with the mark that are none of those in use.
func (r *reader) unused(used []string) ([]Unused, error) {
	var list []Unused
	for _, parent := range []string{hooksDir, skillsDir} {
		// If no file is needed here, it does not matter what is in the way.
		if there, err := (&reader{fsys: r.fsys}).reach(parent, true); err != nil {
			return nil, err
		} else if !there {
			continue
		}
		entries, err := fs.ReadDir(r.fsys, parent)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			dir := path.Join(parent, e.Name())
			if !e.IsDir() || slices.Contains(used, dir) {
				continue
			}
			name, ours, err := r.mark(dir)
			if err != nil {
				return nil, err
			}
			if ours {
				list = append(list, Unused{dir, name})
			}
		}
	}
	return list, nil
}
