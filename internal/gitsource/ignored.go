package gitsource

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Ignored returns those of the paths that git would leave out of a commit in the repository dir. They do not
// have to exist. A file that is already in the repository is not ignored. If dir is not the root of a
// repository, there are none.
func Ignored(dir string, paths []string) ([]string, error) {
	if _, err := os.Lstat(filepath.Join(dir, ".git")); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	// The configuration of the repository can name a program there, which git runs when it reads the index.
	c := command{global: []string{"-C", dir, "-c", "core.fsmonitor=false"}}
	out, err := c.runWith(strings.Join(paths, "\x00"), "check-ignore", "-z", "--stdin")
	var none *failed
	if errors.As(err, &none) && none.code == 1 {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
}
