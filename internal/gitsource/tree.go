package gitsource

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// Tree is the files of one commit. It is an fs.FS from which files can be read as a whole, with
// fs.ReadFile, and nothing else.
type Tree struct {
	command command
	entries map[string]entry
}

type entry struct{ mode, id string }

// The modes that Git gives to what is not an ordinary file.
const (
	modeDirectory = "040000"
	modeSymlink   = "120000"
	modeSubmodule = "160000"
)

func (r *Repo) list(commit string) (*Tree, error) {
	out, err := r.command.run("ls-tree", "-r", "-t", "-z", "--full-tree", commit)
	if err != nil {
		return nil, fmt.Errorf("the files of the commit cannot be read; if this is a checkout, %s: %w", needsCompleteClone, err)
	}
	t := &Tree{r.command, map[string]entry{}}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if line == "" {
			continue // an empty commit
		}
		about, name, _ := strings.Cut(line, "\t")
		fields := strings.Fields(about) // mode, type, id
		if len(fields) != 3 {
			return nil, fmt.Errorf("git ls-tree: unexpected line %q", line)
		}
		t.entries[name] = entry{fields[0], fields[2]}
	}
	return t, nil
}

// Open exists because an fs.FS needs it. It always fails.
func (t *Tree) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: errors.ErrUnsupported}
}

// ReadFile returns the bytes of a file as they were committed.
func (t *Tree) ReadFile(name string) ([]byte, error) {
	fail := func(err error) ([]byte, error) {
		return nil, &fs.PathError{Op: "read", Path: name, Err: err}
	}
	if err := CheckPath(name); err != nil {
		return fail(err)
	}
	for dir := name; dir != "."; dir = path.Dir(dir) {
		switch t.entries[dir].mode {
		case modeSymlink:
			return fail(fmt.Errorf("%s is a symbolic link; a source cannot contain one", dir))
		case modeSubmodule:
			return fail(fmt.Errorf("%s is a submodule; a source cannot contain one", dir))
		}
	}
	switch e, ok := t.entries[name]; {
	case !ok && name != ".":
		return fail(fs.ErrNotExist)
	case !ok || e.mode == modeDirectory:
		return fail(errors.New("is a directory"))
	default:
		data, err := t.command.run("cat-file", "blob", e.id)
		if err != nil {
			return fail(fmt.Errorf("the file cannot be read; if this is a checkout, %s: %w", needsCompleteClone, err))
		}
		return data, nil
	}
}
