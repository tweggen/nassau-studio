package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/binding"
	"go.nassau-records.de/bahamas/internal/compile"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// job is what sync, check and explain are asked to compile. If it names no process, the manifest and the
// lock do.
type job struct {
	checkout              string // a clone to read the locked commit from
	process, binding, out string
	targets, tags         []string
	profile               string
	overlays              []string // directories
	params                map[string]string
	outputsOnly           bool
	digestsOnly           bool // check: compare with the lock alone, without the source
	offline               bool // read the locked commit from the cache and contact no server

	line string // explain: such as AGENTS.md:12; empty if none is given
}

// output is a file that is needed and what is on disk in its place.
type output struct {
	target.File
	disk     string
	found    bool
	same     bool // nothing has to be written
	packaged bool // a file of a package. Only its bytes count, and a report names it only if it is not the same

	// For the file of a target: its name, and where the text comes from.
	target string
	origin *compile.Origin
}

func newOutput(f target.File, disk string, found bool) output {
	return output{File: f, disk: disk, found: found, same: found && f.Current(disk)}
}

func parseJob(command string, args []string) (job, error) {
	var j job
	set := flag.NewFlagSet("", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.StringVar(&j.process, "process", "", "")
	set.StringVar(&j.binding, "binding", "", "")
	set.StringVar(&j.out, "out", ".", "")
	set.StringVar(&j.checkout, "source", "", "")
	set.BoolVar(&j.digestsOnly, "digests-only", false, "")
	set.BoolVar(&j.offline, "offline", false, "")
	set.BoolVar(&j.outputsOnly, "outputs-only", false, "")
	j.choices(set)
	set.Func("tags", "", func(s string) error {
		for tag := range strings.SplitSeq(s, ",") {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				return errors.New("a tag is empty")
			}
			j.tags = append(j.tags, tag)
		}
		return nil
	})
	err := set.Parse(args)
	if command == "explain" && err == nil && set.NArg() > 0 {
		if j.line = set.Arg(0); j.line == "" {
			return job{}, errors.New("FILE:LINE is empty")
		}
		err = set.Parse(set.Args()[1:]) // The line can stand before the flags.
	}
	if err != nil {
		return job{}, err
	}
	if set.NArg() > 0 {
		return job{}, fmt.Errorf("unexpected argument %q", set.Arg(0))
	}
	other := "" // an argument that belongs to the form without a manifest
	noSource := false
	set.Visit(func(f *flag.Flag) {
		if !slices.Contains([]string{"out", "source", "digests-only", "offline"}, f.Name) {
			other = f.Name
		}
		noSource = noSource || f.Name == "source" && j.checkout == ""
	})
	switch {
	case noSource:
		return job{}, errors.New("--source needs a directory")
	case j.digestsOnly && command != "check":
		return job{}, errors.New("--digests-only belongs to check")
	case j.digestsOnly && j.checkout != "":
		return job{}, errors.New("--digests-only reads no source, so it cannot be used with --source")
	case j.offline && (j.checkout != "" || j.digestsOnly):
		return job{}, errors.New("--offline cannot be used with --source or --digests-only, which contact no server either")
	case other == "":
		return j, nil
	case command == "explain":
		return job{}, fmt.Errorf("--%s is for a repository without a manifest, and explain needs one", other)
	case j.checkout != "" || j.digestsOnly || j.offline:
		return job{}, fmt.Errorf("--source, --offline and --digests-only are for a repository with a manifest and cannot be used with --%s", other)
	case j.process == "":
		return job{}, errors.New("--process DIR is missing")
	case j.binding == "":
		return job{}, errors.New("--binding FILE is missing")
	case len(j.targets) == 0:
		return job{}, fmt.Errorf("--target NAME is missing; there are %s", strings.Join(target.Names, ", "))
	}
	slices.Sort(j.targets)
	return j, nil
}

// choices defines the arguments that sync and init both have for what to compile.
func (j *job) choices(set *flag.FlagSet) {
	j.params = map[string]string{}
	named := func(what string, to func(string)) func(string) error {
		return func(s string) error {
			if s == "" {
				return fmt.Errorf("it needs %s", what)
			}
			to(s)
			return nil
		}
	}
	set.Func("profile", "", named("a name", func(s string) { j.profile = s }))
	set.Func("overlay", "", named("a directory", func(s string) { j.overlays = append(j.overlays, s) }))
	set.Func("target", "", func(s string) error {
		if !slices.Contains(target.Names, s) {
			return fmt.Errorf("there are %s", strings.Join(target.Names, ", "))
		}
		if !slices.Contains(j.targets, s) {
			j.targets = append(j.targets, s)
		}
		return nil
	})
	set.Func("param", "", func(s string) error {
		name, value, ok := strings.Cut(s, "=")
		if !ok {
			return errors.New("write it as ADAPTER.NAME=VALUE")
		}
		if _, twice := j.params[name]; twice {
			return fmt.Errorf("%s is given twice", name)
		}
		j.params[name] = value
		return nil
	})
}

func checkRoot(dir string) error {
	if info, err := os.Stat(dir); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	return nil
}

// compile compiles the process that the arguments name, for every target. It writes nothing.
func (j job) compile() ([]output, []string, error) {
	if err := checkRoot(j.out); err != nil {
		return nil, nil, err
	}
	v := vocab.Builtin()
	onDisk := func(dir string) (fs.FS, string) { return os.DirFS(dir), filepath.ToSlash(filepath.Clean(dir)) }
	files, dir := onDisk(j.process)
	p, err := source.Load(files, dir, v)
	if err != nil {
		return nil, nil, err
	}
	p, err = withOverlays(p, j.overlays, onDisk, v)
	if err != nil {
		return nil, nil, err
	}
	tags, err := p.ProfileTags(j.profile, j.tags)
	if err != nil {
		return nil, nil, err
	}
	b, err := binding.Load(j.binding, j.params, v)
	if err != nil {
		return nil, nil, err
	}
	return compileFor(p, b, j.targets, tags, j.out, j.outputsOnly)
}

// withOverlays adds the overlays in some directories to a process. open returns the files of a directory,
// and how errors name it.
func withOverlays(p *source.Process, dirs []string, open func(string) (fs.FS, string), v *vocab.Vocabulary) (*source.Process, error) {
	var overlays []*source.Overlay
	for _, dir := range dirs {
		files, name := open(dir)
		o, err := source.LoadOverlay(files, name, p, v)
		if err != nil {
			return nil, err
		}
		overlays = append(overlays, o)
	}
	return p.With(overlays)
}

func targetProcess(p *source.Process, b *binding.Binding) target.Process {
	return target.Process{Name: p.Name, Version: p.Version, Title: p.Title, Output: p.Output, Binding: b.Name}
}

func compileFor(p *source.Process, b *binding.Binding, targets, tags []string, root string, outputsOnly bool) (outputs []output, warnings []string, err error) {
	read := func(path string) (string, bool, error) { return target.Read(root, path) }
	var files []target.File
	for _, name := range targets {
		result, err := compile.Compile(p, b.For(name), tags)
		if err != nil {
			return nil, nil, err
		}
		for _, w := range result.Warnings {
			if !slices.Contains(warnings, w.Error()) {
				warnings = append(warnings, w.Error())
			}
		}
		compiled := targetProcess(p, b)
		compiled.Text = result.Text
		f, err := target.Plan(name, compiled, outputsOnly, read)
		if err != nil {
			return nil, nil, err
		}
		disk, found, err := read(f.Path)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, f)
		o := newOutput(f, disk, found)
		o.target, o.origin = name, result.Origin
		outputs = append(outputs, o)
	}
	return outputs, append(warnings, target.Warnings(targets, files, outputsOnly)...), nil
}

// result is what a command prints and its exit code.
type result struct {
	report   string
	code     int
	warnings []string
}

// runJob does what sync, check and explain have in common.
func runJob(name string, args []string, stdout, stderr io.Writer, stopped string, do func(job) (result, error)) int {
	j, err := parseJob(name, args)
	if errors.Is(err, flag.ErrHelp) {
		return write(stdout, stderr, usage)
	}
	if err != nil {
		return fail(stderr, name+": "+err.Error()+"; see bahamas help")
	}
	r, err := do(j)
	warn(stderr, r.warnings)
	if err != nil {
		return fail(stderr, name+" "+stopped+":\n"+err.Error())
	}
	return max(r.code, write(stdout, stderr, r.report))
}

func warn(stderr io.Writer, warnings []string) {
	for _, w := range warnings {
		fmt.Fprintf(stderr, "bahamas: warning: %s\n", visible(w))
	}
}

func runSync(args []string, stdout, stderr io.Writer) int {
	return runJob("sync", args, stdout, stderr, "stopped, and nothing was written", func(j job) (result, error) {
		compile := j.compile
		if j.process == "" {
			compile = func() ([]output, []string, error) { return fromLock(j) }
		}
		outputs, warnings, err := compile()
		if err != nil {
			return result{}, err
		}
		report, code, err := writeOutputs(j.out, outputs)
		return result{report, code, warnings}, err
	})
}

// fromLock compiles the commit in the lock for sync.
func fromLock(j job) ([]output, []string, error) {
	r, l, err := openSource(j, orArguments)
	if err != nil {
		return nil, nil, err
	}
	c, err := r.compile(l)
	if err == nil {
		err = r.addIgnored(c)
	}
	if err != nil {
		return nil, nil, err
	}
	return c.outputs, c.warnings, nil
}

// writeOutputs writes the files that are not current, all or none, and reports what a person has to
// do.
func writeOutputs(root string, outputs []output) (string, int, error) {
	var report strings.Builder
	var stale []target.File
	code := exitOK
	for _, o := range outputs {
		switch {
		case o.Blocked:
		case o.same:
			if !o.packaged {
				fmt.Fprintf(&report, "%s is current.\n", o.Path)
			}
		default:
			fmt.Fprintf(&report, "%s is written.\n", o.Path)
			stale = append(stale, o.File)
		}
	}
	for _, o := range outputs {
		if o.Todo != "" {
			fmt.Fprintf(&report, "\nTo do by hand: %s\n", o.Todo)
			code = exitProblem
		}
	}
	return report.String(), code, target.Write(root, stale)
}

var plainArgument = regexp.MustCompile(`^[A-Za-z0-9_./:=,@%+-]+$`)

// quoted writes arguments the way a shell reads them.
func quoted(args []string) string {
	var b strings.Builder
	for _, arg := range args {
		if !plainArgument.MatchString(arg) {
			arg = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
		b.WriteString(" " + arg)
	}
	return b.String()
}
