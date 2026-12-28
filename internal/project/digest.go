package project

import (
	"cmp"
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

// CompareVersions compares two semantic versions. It returns by how much b is newer than a: 3 for a
// new major version, 2 and 1 for a new minor version and patch, 0 if these three numbers are the
// same. It is negative if b is older.
func CompareVersions(a, b string) int {
	split := func(v string) []string {
		v, _, _ = strings.Cut(v, "-")
		return strings.Split(v, ".")
	}
	x, y := split(a), split(b)
	for i := range 3 {
		// The numbers have no leading zeros, so the longer one is larger.
		if c := cmp.Or(cmp.Compare(len(y[i]), len(x[i])), cmp.Compare(y[i], x[i])); c != 0 {
			return c * (3 - i)
		}
	}
	return 0
}
