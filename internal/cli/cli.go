// Package cli implements the commands of bahamas.
package cli

import (
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
)

// The exit codes of every command. 1 is reserved for a command that worked and found something
// to report, such as a difference; that is not an error.
const (
	exitOK    = 0
	exitError = 2
)

const usage = `Usage: bahamas <command>

Commands:
  version   print the version of this binary
  help      print this text
`

// Run executes the command named by args, which excludes the program name, and returns the
// exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitError
	}
	switch args[0] {
	case "version", "--version":
		if len(args) > 1 {
			return fail(stderr, "version takes no arguments")
		}
		return write(stdout, stderr, versionLine())
	case "help", "--help", "-h":
		return write(stdout, stderr, usage)
	default:
		return fail(stderr, fmt.Sprintf("unknown command %q; see bahamas help", args[0]))
	}
}

func fail(stderr io.Writer, message string) int {
	fmt.Fprintf(stderr, "bahamas: %s\n", message)
	return exitError
}

// write reports a failed write, for example to a full disk, instead of exiting with 0.
func write(stdout, stderr io.Writer, text string) int {
	if _, err := io.WriteString(stdout, text); err != nil {
		return fail(stderr, err.Error())
	}
	return exitOK
}

func versionLine() string {
	info, _ := debug.ReadBuildInfo()
	return fmt.Sprintf("bahamas %s (%s, %s/%s)\n",
		moduleVersion(info), runtime.Version(), runtime.GOOS, runtime.GOARCH)
}

// moduleVersion returns the version the Go tool recorded in the binary. It takes it from the git
// tag or commit that was built, so a release needs no version number in the source.
func moduleVersion(info *debug.BuildInfo) string {
	if info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "devel"
	}
	return info.Main.Version
}
