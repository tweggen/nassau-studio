package project

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

// Digest returns the SHA-256 of data in hexadecimal digits.
func Digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Recorder is a file system that remembers the digest of every file that is read from it.
type Recorder struct {
	fs.FS
	Digests map[string]string
}

// NewRecorder returns a recorder for the files of fsys.
func NewRecorder(fsys fs.FS) *Recorder { return &Recorder{fsys, map[string]string{}} }

// ReadFile makes the recorder an fs.ReadFileFS.
func (r *Recorder) ReadFile(name string) ([]byte, error) {
	data, err := fs.ReadFile(r.FS, name)
	if err == nil {
		r.Digests[name] = Digest(data)
	}
	return data, err
}

// All returns one digest for all files that were read: that of the list that sha256sum prints for
// them, sorted by path.
func (r *Recorder) All() string {
	var list strings.Builder
	for _, name := range slices.Sorted(maps.Keys(r.Digests)) {
		fmt.Fprintf(&list, "%s  %s\n", r.Digests[name], name)
	}
	return Digest([]byte(list.String()))
}
