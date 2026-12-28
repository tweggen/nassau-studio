// Package cli implements the commands of bahamas.
package cli

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"unicode"

	"go.nassau-records.de/bahamas/internal/adapter"
	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// The exit codes of every command. 1 is reserved for a command that worked and found something
// to report, such as a difference; that is not an error.
const (
	exitOK      = 0
	exitProblem = 1
	exitError   = 2
)

const usage = `Usage: bahamas <command>

Commands:
  upgrade             take the newest commit of the source that .bahamas.toml names, write it into
                      .bahamas.lock and compile
  sync                compile a process and write the files of the targets
  check               compile the same and compare it with the files; writes nothing
  adapter check DIR   check the adapter in a directory against the format
  version             print the version of this binary
  help                print this text

Without --process, sync and check use the commit in .bahamas.lock.

Arguments of upgrade, and of sync and check without --process:
  --out DIR           the root of the repository; the current directory by default
  --source DIR        not upgrade: read the commit from this clone of the source and use no network
  --offline           not upgrade: use only what an earlier run has fetched; check then does not test
                      whether the branch or tag of the manifest contains the commit
  --digests-only      only check: compare with the digests in the lock, without the source
  --major             only upgrade: accept a new major version of the process

Arguments of sync and check without a manifest:
  --process DIR       the process source
  --binding FILE      the binding
  --target NAME       agents-md, claude-md or cursor-rules; can be repeated
  --tags A,B          the tags that apply
  --param A.NAME=X    a parameter of the adapter A, instead of the one in the binding;
                      can be repeated
  --out DIR           the root of the repository; the current directory by default
  --outputs-only      DIR is not the root of a repository, so nothing has to import the output

The DIR of adapter check can also be builtin:NAME, for an adapter in this binary.

Exit codes: 0 all is well; 1 there is something to do, such as a difference or a line to add by
hand; 2 an error, after which nothing has changed.
`

// Run executes the command named by args, which excludes the program name, and returns the
// exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitError
	}
	switch args[0] {
	case "upgrade":
		return runUpgrade(args[1:], stdout, stderr)
	case "sync":
		return runSync(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "adapter":
		if len(args) != 3 || args[1] != "check" {
			return fail(stderr, "write it as: bahamas adapter check DIR")
		}
		return checkAdapter(args[2], stdout, stderr)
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

// visible replaces the characters that can control a terminal or turn around a line. Messages show
// parts of files that may come from someone else.
func visible(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			fmt.Fprintf(&b, "\\u%04x", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func fail(stderr io.Writer, message string) int {
	fmt.Fprintf(stderr, "bahamas: %s\n", visible(message))
	return exitError
}

// write reports a failed write, for example to a full disk, instead of exiting with 0.
func write(stdout, stderr io.Writer, text string) int {
	if _, err := io.WriteString(stdout, visible(text)); err != nil {
		return fail(stderr, err.Error())
	}
	return exitOK
}

// checkAdapter reports the defects of an adapter on stdout, because they are the result.
func checkAdapter(ref string, stdout, stderr io.Writer) int {
	a, err := adapter.Open("", ref, vocab.Builtin())
	var defects diag.Problems
	if errors.As(err, &defects) {
		text := defects.Error() + "\n" + fmt.Sprintf("%s is not valid. Defects: %d.\n", ref, len(defects))
		return max(exitProblem, write(stdout, stderr, text))
	}
	if err != nil {
		return fail(stderr, err.Error())
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s is valid: %s %s.\n", ref, a.Name, a.Version)
	for _, group := range slices.Sorted(maps.Keys(a.Groups)) {
		fmt.Fprintf(&b, "  %s: %s\n", group, strings.Join(a.Provides(group), ", "))
	}
	if private := a.PrivateNotes(); len(private) > 0 {
		fmt.Fprintf(&b, "Private notes, which other processes do not know: %s.\n", strings.Join(private, ", "))
	}
	b.WriteString("This check only reads the adapter. It does not prove that a call works.\n")
	return write(stdout, stderr, b.String())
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
