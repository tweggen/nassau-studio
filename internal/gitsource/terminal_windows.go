package gitsource

import (
	"os"
	"syscall"
)

// isTerminal reports whether someone can answer a question.
func isTerminal(f *os.File) bool {
	var mode uint32
	return syscall.GetConsoleMode(syscall.Handle(f.Fd()), &mode) == nil
}
