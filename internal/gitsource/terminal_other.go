//go:build !windows

package gitsource

import "os"

// isTerminal reports whether someone can answer a question. It takes other character devices for a
// terminal, except the null device; git then finds out itself that it cannot ask.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}
