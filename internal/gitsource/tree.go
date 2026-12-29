package gitsource

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Tree is the files of one commit. It is an fs.FS whose directories can be listed and whose files can be
// read as a whole, with fs.ReadFile. Only reading a file runs git.
type Tree struct {
	command command
	entries map[string]entry
	names   map[string][]string // what each directory has, sorted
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
	t := &Tree{r.command, map[string]entry{}, map[string][]string{}}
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
		dir, base := ".", name
		if i := strings.LastIndexByte(name, '/'); i >= 0 {
			dir, base = name[:i], name[i+1:]
		}
		t.names[dir] = append(t.names[dir], base)
	}
	t.entries["."] = entry{mode: modeDirectory}
	for _, names := range t.names {
		slices.Sort(names) // Git sorts a directory as if its name ended with /
	}
	return t, nil
}

// find returns the entry at a path. It follows no link.
func (t *Tree) find(name string) (entry, error) {
	if err := CheckPath(name); err != nil {
		return entry{}, err
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if err := t.entries[dir].leadsAway(dir); err != nil {
			return entry{}, err
		}
	}
	e, ok := t.entries[name]
	if !ok {
		return entry{}, fs.ErrNotExist
	}
	return e, nil
}

// leadsAway reports why the content of the entry is not in this tree.
func (e entry) leadsAway(name string) error {
	switch e.mode {
	case modeSymlink:
		return fmt.Errorf("%s is a symbolic link; a source cannot contain one", name)
	case modeSubmodule:
		return fmt.Errorf("%s is a submodule; a source cannot contain one", name)
	}
	return nil
}

// Lstat says what an entry is. Its size is not known without reading the file, so it is always 0.
func (t *Tree) Lstat(name string) (fs.FileInfo, error) {
	e, err := t.find(name)
	if err != nil {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: err}
	}
	return info{path.Base(name), e.fileMode()}, nil
}

// Stat is like Lstat, but fails for a symbolic link.
func (t *Tree) Stat(name string) (fs.FileInfo, error) {
	e, err := t.find(name)
	if err == nil && e.mode == modeSymlink {
		err = e.leadsAway(name)
	}
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	return info{path.Base(name), e.fileMode()}, nil
}

// ReadLink exists because fs.Lstat asks only a file system that has it. It always fails.
func (t *Tree) ReadLink(name string) (string, error) {
	return "", &fs.PathError{Op: "readlink", Path: name, Err: errors.ErrUnsupported}
}

// ReadDir lists a directory.
func (t *Tree) ReadDir(name string) ([]fs.DirEntry, error) {
	e, err := t.find(name)
	if err == nil {
		err = e.leadsAway(name)
	}
	if err == nil && e.mode != modeDirectory {
		err = errors.New("is not a directory")
	}
	var list []fs.DirEntry
	for _, base := range t.names[name] {
		// git add makes no such tree, but somebody can, and it would lead a caller in a circle.
		if base == "." || !fs.ValidPath(base) {
			err = fmt.Errorf("contains the name %q, which no file can have", base)
		}
		list = append(list, fs.FileInfoToDirEntry(info{base, t.entries[path.Join(name, base)].fileMode()}))
	}
	if err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: err}
	}
	return list, nil
}

// Open succeeds only for a directory, and what it returns has only Stat. fs.Stat needs that below fs.Sub.
func (t *Tree) Open(name string) (fs.File, error) {
	if i, err := t.Stat(name); err == nil && i.IsDir() {
		return directory{i}, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: errors.ErrUnsupported}
}

type directory struct{ info fs.FileInfo }

func (d directory) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d directory) Read([]byte) (int, error)   { return 0, errors.ErrUnsupported }
func (d directory) Close() error               { return nil }

func (e entry) fileMode() fs.FileMode {
	switch {
	case e.mode == modeDirectory:
		return fs.ModeDir | 0o755
	case e.mode == modeSymlink:
		return fs.ModeSymlink | 0o777
	case strings.HasPrefix(e.mode, "100"):
		if permissions, err := strconv.ParseUint(e.mode[3:], 8, 9); err == nil {
			return fs.FileMode(permissions)
		}
	}
	return fs.ModeIrregular
}

// info is what a tree knows about an entry.
type info struct {
	name string
	mode fs.FileMode
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return 0 }
func (i info) Mode() fs.FileMode  { return i.mode }
func (i info) ModTime() time.Time { return time.Time{} }
func (i info) IsDir() bool        { return i.mode.IsDir() }
func (i info) Sys() any           { return nil }

// ReadFile returns the bytes of a file as they were committed.
func (t *Tree) ReadFile(name string) ([]byte, error) {
	e, err := t.find(name)
	if err == nil {
		err = e.leadsAway(name)
	}
	if err == nil && e.mode == modeDirectory {
		err = errors.New("is a directory")
	}
	var data []byte
	if err == nil {
		if data, err = t.command.run("cat-file", "blob", e.id); err != nil {
			err = fmt.Errorf("the file cannot be read; if this is a checkout, %s: %w", needsCompleteClone, err)
		}
	}
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: name, Err: err}
	}
	return data, nil
}
