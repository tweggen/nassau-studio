// Package cli implements the commands of bahamas.
package cli

import (
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"strings"

	"go.nassau-records.de/bahamas/internal/syntax"
)

// The exit codes of every command. 1 is reserved for a command that worked and found something
// to report, such as a difference; that is not an error.
const (
	exitOK      = 0
	exitProblem = 1
	exitError   = 2
)

// commands are the accepted first arguments, in the order the usage lists them.
var commands = []string{"init", "upgrade", "sync", "check", "explain", "adapter", "version", "help", "--version", "--help", "-h"}

const usage = `Usage: bahamas <command>

Commands:
  init                write .bahamas.toml and do the first upgrade
  init --prompt       print a prompt for an agent that divides the old instructions of a repository
  upgrade             take the newest commit of the source that .bahamas.toml names, write it into
                      .bahamas.lock and compile
  sync                compile a process and write the files of the targets, and with a manifest also
                      those of the packages
  check               compile the same and compare it with the files; writes nothing
  explain [FILE:LINE] say where a line of a compiled file comes from; without a line, what is not in
                      the files and why; writes nothing
  adapter check DIR   check the adapter in a directory, and its packages, against the format
  adapter digest DIR  print the text to sign for a package of the adapter in a directory
  version             print the version of this binary
  help                print this text

Without --process, sync and check use the commit in .bahamas.lock.

Arguments of init:
  --git URL           the repository of the process
  --binding FILE      the binding in that repository
  --ref NAME          the branch or tag to follow; main by default
  --process DIR       the process source in that repository; process by default
  --target NAME       agents-md, claude-md or cursor-rules; can be repeated; by default those that fit
                      the instruction files in the repository
  --profile NAME      a profile of the process; required if the process has any
  --overlay DIR       an overlay in that repository; can be repeated
  --param A.NAME=X    a parameter of the adapter A; can be repeated
  --out DIR           the root of the repository; the current directory by default
With --prompt, only --source, --offline and --out, as for sync.

Arguments of upgrade and explain, and of sync and check without --process:
  --out DIR           the root of the repository; the current directory by default
  --source DIR        not upgrade: read the commit from this clone of the source and use no network
  --offline           not upgrade: use only what an earlier run has fetched; check then does not test
                      whether the branch or tag of the manifest contains the commit
  --digests-only      only check: compare with the digests in the lock and with the signatures of the
                      packages, without the source
  --major             only upgrade: accept a new major version of the process

Arguments of sync and check without a manifest:
  --process DIR       the process source
  --binding FILE      the binding
  --target NAME       agents-md, claude-md or cursor-rules; can be repeated
  --profile NAME      a profile of the process; required if the process has any
  --tags A,B          the tags that apply, besides those of the profile
  --overlay DIR       an overlay of the process; can be repeated
  --param A.NAME=X    a parameter of the adapter A, instead of the one in the binding;
                      can be repeated
  --out DIR           the root of the repository; the current directory by default
  --outputs-only      DIR is not the root of a repository, so nothing has to import the output

The DIR of adapter check can also be builtin:NAME, for an adapter in this binary.

Argument of adapter check:
  --signer "KEY"      each package has to have a valid signature by this public key, which is the
                      key itself, such as "ssh-ed25519 AAAA...", and not the name of a file

Argument of adapter digest:
  --harness NAME      the harness of the package; required if the adapter has several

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
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "upgrade":
		return runUpgrade(args[1:], stdout, stderr)
	case "sync":
		return runSync(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "explain":
		return runExplain(args[1:], stdout, stderr)
	case "adapter":
		return runAdapter(args[1:], stdout, stderr)
	case "version", "--version":
		if len(args) > 1 {
			return fail(stderr, "version takes no arguments")
		}
		return write(stdout, stderr, versionLine())
	case "help", "--help", "-h":
		return write(stdout, stderr, usage)
	default:
		if suggestion := suggest(args[0], commands); suggestion != "" {
			return fail(stderr, fmt.Sprintf("unknown command %q; did you mean %q?", args[0], suggestion))
		}
		return fail(stderr, fmt.Sprintf("unknown command %q; see bahamas help", args[0]))
	}
}

// suggest returns the candidate that name was probably meant to be: the closest one, if that is at
// most two edits away and less than the length of the candidate. A tie goes to the candidate that
// is listed first.
func suggest(name string, candidates []string) string {
	best := ""
	bestDistance := 3 // no candidate more than two edits away can win
	for _, candidate := range candidates {
		d := distance(name, candidate)
		if d > 2 || d >= len([]rune(candidate)) || d >= bestDistance {
			continue
		}
		best, bestDistance = candidate, d
	}
	return best
}

// distance is the Levenshtein distance between a and b in runes: the least number of insertions,
// deletions and replacements of one rune that turn a into b.
func distance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	last := make([]int, len(br)+1)
	for j := range last {
		last[j] = j
	}
	for i, ra := range ar {
		cur := make([]int, len(br)+1)
		cur[0] = i + 1
		for j, rb := range br {
			cost := 1
			if ra == rb {
				cost = 0
			}
			cur[j+1] = min(last[j]+cost, cur[j]+1, last[j+1]+1)
		}
		last = cur
	}
	return last[len(br)]
}

// visible replaces the characters that mislead a reader. Messages show parts of files that may come
// from someone else.
func visible(s string) string {
	var b strings.Builder
	for _, r := range s {
		if syntax.Misleads(r) {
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
