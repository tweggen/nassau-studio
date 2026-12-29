package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/adapter"
	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/vocab"
	"go.nassau-records.de/bahamas/internal/wiring"
)

func runAdapter(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 2 && args[0] == "check":
		return checkAdapter(args[1], stdout, stderr)
	case len(args) > 0 && args[0] == "digest":
		return digestPackage(args[1:], stdout, stderr)
	}
	return fail(stderr, "write it as: bahamas adapter check DIR, or: bahamas adapter digest DIR [--harness NAME]")
}

// openAdapter reads an adapter and its packages. The error is a diag.Problems value with the defects
// of all of them if they could be read.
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
		return nil, nil, defects
	}
	return a, packages, nil
}

// checkAdapter reports the defects of an adapter on stdout, because they are the result.
func checkAdapter(ref string, stdout, stderr io.Writer) int {
	a, packages, err := openAdapter(ref)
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
	for _, p := range packages {
		describePackage(&b, p)
	}
	b.WriteString("This check only reads the adapter. It does not prove that a call works.\n")
	return write(stdout, stderr, b.String())
}

func describePackage(b *strings.Builder, p *wiring.Package) {
	fmt.Fprintf(b, "It has a package for %s: version %s, files: %d.\n", p.Harness, p.Version, len(p.Files))
	for _, h := range p.Hooks {
		fmt.Fprintf(b, "  hook: %s runs %s\n", h.Event, h.Run)
	}
	for _, skill := range p.Skills() {
		fmt.Fprintf(b, "  skill: %s\n", skill)
	}
	if p.Signature != nil {
		fmt.Fprintf(b, "  %s is there, but this check does not verify it.\n", wiring.SignatureName)
	}
}

// digestPackage prints the text that is signed for a package, and nothing else on stdout.
func digestPackage(args []string, stdout, stderr io.Writer) int {
	harness := ""
	set := flag.NewFlagSet("", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.Func("harness", "", func(s string) error {
		if !slices.Contains(wiring.Harnesses, s) {
			return fmt.Errorf("there are %s", strings.Join(wiring.Harnesses, ", "))
		}
		harness = s
		return nil
	})
	err := set.Parse(args)
	dir := set.Arg(0)
	if err == nil && dir != "" {
		err = set.Parse(set.Args()[1:]) // The directory can stand before the flag.
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		return write(stdout, stderr, usage)
	case err != nil:
		return fail(stderr, "adapter digest: "+err.Error()+"; see bahamas help")
	case dir == "" || set.NArg() > 0:
		return fail(stderr, "write it as: bahamas adapter digest DIR [--harness NAME]")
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
