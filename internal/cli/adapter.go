package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/adapter"
	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/sshsig"
	"go.nassau-records.de/bahamas/internal/vocab"
	"go.nassau-records.de/bahamas/internal/wiring"
)

func runAdapter(args []string, stdout, stderr io.Writer) int {
	// Any other message about a wrong argument would repeat it, and CI keeps what is printed.
	if slices.ContainsFunc(args, sshsig.IsPrivate) {
		return fail(stderr, sshsig.ErrPrivate.Error())
	}
	if len(args) > 0 {
		switch listed(args[0], adapterCommands) {
		case "check":
			return checkAdapter(args[1:], stdout, stderr)
		case "digest":
			return digestPackage(args[1:], stdout, stderr)
		}
		if suggestion := suggest(args[0], adapterCommands); suggestion != "" {
			return fail(stderr, fmt.Sprintf("adapter: unknown command %q; did you mean %q?", args[0], suggestion))
		}
	}
	return fail(stderr, "write it as: "+usageCheck+", or: "+usageDigest)
}

// adapterCommands are the accepted subcommands of adapter, in the order the usage lists them.
// runAdapter takes no others.
var adapterCommands = []string{"check", "digest"}

const (
	usageCheck  = `bahamas adapter check DIR [--signer "KEY"]`
	usageDigest = "bahamas adapter digest DIR [--harness NAME]"
)

// parseDir reads arguments that are flags and one directory, in any order. If it returns no directory,
// the command ends with the exit code.
func parseDir(set *flag.FlagSet, args []string, usageLine string, stdout, stderr io.Writer) (dir string, code int) {
	set.SetOutput(io.Discard)
	err := set.Parse(args)
	dir = set.Arg(0)
	if err == nil && dir != "" {
		err = set.Parse(set.Args()[1:]) // The directory can stand before the flag.
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		return "", write(stdout, stderr, usage)
	case err != nil:
		return "", fail(stderr, set.Name()+": "+err.Error()+"; see bahamas help")
	case dir == "" || set.NArg() > 0:
		return "", fail(stderr, "write it as: "+usageLine)
	}
	return dir, exitOK
}

// openAdapter reads an adapter and its packages. The error is a diag.Problems value with the defects
// of all of them if they could be read. The packages without defects are then returned as well.
func openAdapter(ref string) (*adapter.Adapter, []*wiring.Package, error) {
	a, err := adapter.Open("", ref, vocab.Builtin())
	var defects, more diag.Problems
	if strings.HasPrefix(ref, adapter.BuiltinPrefix) || err != nil && !errors.As(err, &defects) {
		return a, nil, err
	}
	name := "" // not known if the adapter has defects
	if a != nil {
		name = a.Name
	}
	dir := filepath.Clean(ref)
	packages, err := wiring.Load(os.DirFS(dir), filepath.ToSlash(dir), name)
	if err != nil && !errors.As(err, &more) {
		return nil, nil, err
	}
	if defects = append(defects, more...); len(defects) > 0 {
		return nil, packages, defects
	}
	return a, packages, nil
}

// checkAdapter reports the defects of an adapter on stdout, because they are the result.
func checkAdapter(args []string, stdout, stderr io.Writer) int {
	var signer *sshsig.Key // nil if no signature is asked for
	var badKey error
	set := flag.NewFlagSet("adapter check", flag.ContinueOnError)
	set.Func("signer", "", func(s string) error {
		// An error returned here would repeat the value, and that can be a private key.
		if signer != nil {
			badKey = errors.New("it is given twice")
			return nil
		}
		key, err := sshsig.ParseKey(s)
		signer, badKey = &key, err
		return nil
	})
	ref, code := parseDir(set, args, usageCheck, stdout, stderr)
	if ref == "" {
		return code
	}
	if badKey != nil {
		return fail(stderr, "--signer: "+badKey.Error())
	}

	a, packages, err := openAdapter(ref)
	var defects diag.Problems
	if err != nil && !errors.As(err, &defects) {
		return fail(stderr, err.Error())
	}
	if signer != nil {
		if err == nil && len(packages) == 0 {
			return fail(stderr, ref+" has no package, so there is no signature to verify; leave out --signer")
		}
		for _, p := range packages {
			if err := p.Verify(*signer); err != nil {
				file := path.Join(filepath.ToSlash(filepath.Clean(ref)), p.Harness, wiring.SignatureName)
				defects = append(defects, diag.Problem{Pos: diag.Pos{File: file}, Message: err.Error()})
			}
		}
	}
	if len(defects) > 0 {
		text := defects.Error() + "\n" + fmt.Sprintf("%s is not valid. Defects: %d.\n", ref, len(defects))
		return max(exitProblem, write(stdout, stderr, text))
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s is valid: %s %s.\n", ref, a.Name, a.Version)
	for _, group := range slices.Sorted(maps.Keys(a.Groups)) {
		fmt.Fprintf(&b, "  %s: %s\n", group, strings.Join(a.Provides(group), ", "))
	}
	if private := a.PrivateNotes(); len(private) > 0 {
		fmt.Fprintf(&b, "Private notes, which other processes do not know: %s.\n", strings.Join(private, ", "))
	}
	for _, p := range packages {
		describePackage(&b, p, signer)
	}
	b.WriteString("This check only reads the adapter. It does not prove that a call works.\n")
	return write(stdout, stderr, b.String())
}

// describePackage says what a package has. Its signature has been verified if there is a signer.
func describePackage(b *strings.Builder, p *wiring.Package, signer *sshsig.Key) {
	fmt.Fprintf(b, "It has a package for %s: version %s, files: %d.\n", p.Harness, p.Version, len(p.Files))
	listPrograms(b, p)
	switch {
	case signer != nil:
		fmt.Fprintf(b, "  %s is a valid signature by the key %s.\n", wiring.SignatureName, signer.Fingerprint())
	case p.Signature != nil:
		fmt.Fprintf(b, "  %s is there, but not verified. To verify it, name the key with --signer.\n", wiring.SignatureName)
	}
}

// listPrograms lists what a harness runs or reads because of a package.
func listPrograms(b *strings.Builder, p *wiring.Package) {
	for _, h := range p.Hooks {
		fmt.Fprintf(b, "  hook: %s runs %s\n", h.Event, h.Run)
	}
	for _, skill := range p.Skills() {
		fmt.Fprintf(b, "  skill: %s\n", skill)
	}
}

// digestPackage prints the text that is signed for a package, and nothing else on stdout.
func digestPackage(args []string, stdout, stderr io.Writer) int {
	harness := ""
	set := flag.NewFlagSet("adapter digest", flag.ContinueOnError)
	set.Func("harness", "", func(s string) error {
		if !slices.Contains(wiring.Harnesses, s) {
			return fmt.Errorf("there are %s", strings.Join(wiring.Harnesses, ", "))
		}
		harness = s
		return nil
	})
	dir, code := parseDir(set, args, usageDigest, stdout, stderr)
	if dir == "" {
		return code
	}
	_, packages, err := openAdapter(dir)
	if err != nil {
		return fail(stderr, "adapter digest stopped:\n"+err.Error())
	}
	p, err := choosePackage(packages, harness)
	if err != nil {
		return fail(stderr, dir+" "+err.Error())
	}
	return write(stdout, stderr, p.Text())
}

func choosePackage(packages []*wiring.Package, harness string) (*wiring.Package, error) {
	var names []string
	for _, p := range packages {
		if p.Harness == harness || harness == "" && len(packages) == 1 {
			return p, nil
		}
		names = append(names, p.Harness)
	}
	switch {
	case len(packages) == 0:
		return nil, errors.New("has no package")
	case harness == "":
		return nil, fmt.Errorf("has several packages; choose one with --harness: %s", strings.Join(names, ", "))
	default:
		return nil, fmt.Errorf("has no package for %s; there are %s", harness, strings.Join(names, ", "))
	}
}
