package target

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// notOurs is an error about a place where Bahamas neither reads nor writes.
type notOurs struct{ error }

// Read returns the content of a file below root, or false if there is none. It follows links as Write
// does, because a message can show parts of the file, for example in the log of a CI job.
func Read(root, path string) (string, bool, error) {
	name, err := resolve(root, path)
	if err != nil {
		return "", false, err
	}
	info, err := os.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() { // a device can have no end
		return "", false, notOurs{fmt.Errorf("%s is not a regular file", path)}
	}
	data, err := os.ReadFile(name)
	return string(data), err == nil, err
}

// rename is replaced in a test.
var rename = os.Rename

// pending is a file whose new content is ready beside it.
type pending struct {
	name string // where symbolic links lead, so that they stay
	temp string
	old  []byte // nil if there was no file
	mode fs.FileMode
}

// resolve returns where a file below root really is after following symbolic links. A repository can
// contain a link that someone else has made, so one that leads out of it, or to the files of git, such
// as a hook, is an error.
func resolve(root, path string) (string, error) {
	root, err := filepath.Abs(root) // a link can be absolute
	if err != nil {
		return "", err
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return "", err
	}
	there, missing := filepath.Join(root, filepath.FromSlash(path)), ""
	for {
		if _, err := os.Lstat(there); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		there, missing = filepath.Dir(there), filepath.Join(filepath.Base(there), missing)
	}
	if there, err = filepath.EvalSymlinks(there); err != nil {
		return "", notOurs{fmt.Errorf("%s: a symbolic link on the way cannot be followed: %w", path, err)}
	}
	name := filepath.Join(there, missing)
	inside, err := filepath.Rel(root, name)
	if err != nil || !filepath.IsLocal(inside) {
		return "", notOurs{fmt.Errorf("%s leads out of the directory through a symbolic link, to %s; remove the link", path, filepath.ToSlash(name))}
	}
	for part := range strings.SplitSeq(filepath.ToSlash(inside), "/") {
		if strings.EqualFold(part, ".git") {
			return "", notOurs{fmt.Errorf("%s is or leads to a file of git, which bahamas does not touch; if it is a symbolic link, remove it", path)}
		}
	}
	return name, nil
}

// Write writes the files below root, all or none: it prepares every content in a temporary file
// first and then renames them. If a rename fails, it puts back what was there.
func Write(root string, files []File) (err error) {
	var ready []pending
	var dirs []string // made here, the inner ones last
	renamed := 0
	defer func() {
		if err == nil {
			return
		}
		for i, p := range ready {
			if i >= renamed {
				os.Remove(p.temp)
			} else if undo := restore(p); undo != nil {
				err = fmt.Errorf("%w; %s could not be put back: %v", err, p.name, undo)
			}
		}
		for i := len(dirs) - 1; i >= 0; i-- {
			os.Remove(dirs[i]) // fails if it is not empty, which is right
		}
	}()
	for _, f := range files {
		name, err := resolve(root, f.Path)
		if err != nil {
			return err
		}
		p := pending{name: name, mode: 0o644}
		made, err := makeDirs(filepath.Dir(p.name))
		dirs = append(dirs, made...)
		if err != nil {
			return err
		}
		if info, err := os.Stat(p.name); err == nil {
			p.mode = info.Mode().Perm()
			if p.old, err = os.ReadFile(p.name); err != nil {
				return err
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if p.temp, err = prepare(p, []byte(f.Want)); err != nil {
			return err
		}
		ready = append(ready, p)
	}
	for _, p := range ready {
		if err := rename(p.temp, p.name); err != nil {
			return err
		}
		renamed++
	}
	return nil
}

func restore(p pending) error {
	if p.old == nil {
		return os.Remove(p.name)
	}
	temp, err := prepare(p, p.old)
	if err != nil {
		return err
	}
	return rename(temp, p.name)
}

// prepare writes the content to a temporary file in the directory of the real one, because a rename
// only works within a file system.
func prepare(p pending, content []byte) (name string, err error) {
	f, err := os.CreateTemp(filepath.Dir(p.name), ".bahamas-*")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	_, err = f.Write(content)
	if closing := f.Close(); err == nil {
		err = closing
	}
	if err == nil {
		err = os.Chmod(f.Name(), p.mode)
	}
	return f.Name(), err
}

// makeDirs makes a directory with those above it, and returns the ones that were not there.
func makeDirs(dir string) (made []string, err error) {
	if _, err := os.Stat(dir); err == nil {
		return nil, nil
	}
	if parent := filepath.Dir(dir); parent != dir {
		if made, err = makeDirs(parent); err != nil {
			return made, err
		}
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return made, err
	}
	return append(made, dir), nil
}
