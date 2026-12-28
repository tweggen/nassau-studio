package project

import (
	"cmp"
	"strings"
)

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
