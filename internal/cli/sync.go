package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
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

// job is what sync and check are asked to compile.
type job struct {
	process, binding, out string
	targets, tags         []string
	params                map[string]string
	outputsOnly           bool
}

// output is a file of a target and what is on disk in its place.
type output struct {
	target.File
	disk  string
	found bool
}

func parseJob(args []string) (job, error) {
	j := job{params: map[string]string{}}
	set := flag.NewFlagSet("", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.StringVar(&j.process, "process", "", "")
	set.StringVar(&j.binding, "binding", "", "")
	set.StringVar(&j.out, "out", ".", "")
	set.BoolVar(&j.outputsOnly, "outputs-only", false, "")
	set.Func("target", "", func(s string) error {
		if !slices.Contains(target.Names, s) {
			return fmt.Errorf("there are %s", strings.Join(target.Names, ", "))
		}
		if !slices.Contains(j.targets, s) {
			j.targets = append(j.targets, s)
		}
		return nil
	})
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
	if err := set.Parse(args); err != nil {
		return job{}, err
	}
	switch {
	case set.NArg() > 0:
		return job{}, fmt.Errorf("unexpected argument %q", set.Arg(0))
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

// compile compiles for every target and compares nothing yet. It writes nothing.
func (j job) compile() (outputs []output, warnings []string, err error) {
	if info, err := os.Stat(j.out); err != nil {
		return nil, nil, err
	} else if !info.IsDir() {
		return nil, nil, fmt.Errorf("%s is not a directory", j.out)
	}
	v := vocab.Builtin()
	p, err := source.Load(os.DirFS(j.process), filepath.ToSlash(filepath.Clean(j.process)), v)
	if err != nil {
		return nil, nil, err
	}
	b, err := binding.Load(j.binding, j.params, v)
	if err != nil {
		return nil, nil, err
	}
	read := func(path string) (string, bool, error) { return target.Read(j.out, path) }
	var files []target.File
	for _, name := range j.targets {
		result, err := compile.Compile(p, b.For(name), j.tags)
		if err != nil {
			return nil, nil, err
		}
		for _, w := range result.Warnings {
			if !slices.Contains(warnings, w.Error()) {
				warnings = append(warnings, w.Error())
			}
		}
		f, err := target.Plan(name, target.Process{
			Name: p.Name, Version: p.Version, Title: p.Title, Output: p.Output,
			Binding: b.Name, Text: result.Text,
		}, j.outputsOnly, read)
		if err != nil {
			return nil, nil, err
		}
		disk, found, err := read(f.Path)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, f)
		outputs = append(outputs, output{f, disk, found})
	}
	return outputs, append(warnings, target.Warnings(j.targets, files, j.outputsOnly)...), nil
}

// runJob does what sync and check have in common.
func runJob(name string, args []string, stdout, stderr io.Writer, do func(job, []output) (string, int, error)) int {
	j, err := parseJob(args)
	if errors.Is(err, flag.ErrHelp) {
		return write(stdout, stderr, usage)
	}
	if err != nil {
		return fail(stderr, name+": "+err.Error()+"; see bahamas help")
	}
	stopped := name + " stopped:\n"
	if name == "sync" {
		stopped = name + " stopped, and nothing was written:\n"
	}
	outputs, warnings, err := j.compile()
	if err != nil {
		return fail(stderr, stopped+err.Error())
	}
	for _, w := range warnings {
		fmt.Fprintf(stderr, "bahamas: warning: %s\n", w)
	}
	report, code, err := do(j, outputs)
	if err != nil {
		return fail(stderr, stopped+err.Error())
	}
	return max(code, write(stdout, stderr, report))
}

func runSync(args []string, stdout, stderr io.Writer) int {
	return runJob("sync", args, stdout, stderr, func(j job, outputs []output) (string, int, error) {
		var report strings.Builder
		var stale []target.File
		code := exitOK
		for _, o := range outputs {
			switch {
			case o.Blocked:
			case o.found && o.Current(o.disk):
				fmt.Fprintf(&report, "%s is current.\n", o.Path)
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
		return report.String(), code, target.Write(j.out, stale)
	})
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	return runJob("check", args, stdout, stderr, func(j job, outputs []output) (string, int, error) {
		var report strings.Builder
		code, stale := exitOK, false
		for _, o := range outputs {
			switch {
			case o.Blocked:
				stale = true
			case !o.found:
				fmt.Fprintf(&report, "%s does not exist.\n\n", o.Path)
				stale = true
			case !o.Current(o.disk):
				fmt.Fprintf(&report, "%s is not what the source compiles to:\n%s\n", o.Path, o.Diff(o.disk))
				stale = true
			default:
				fmt.Fprintf(&report, "%s is current.\n", o.Path)
			}
			if o.Todo != "" {
				fmt.Fprintf(&report, "\nTo do by hand: %s\n\n", o.Todo)
				code = exitProblem
			}
		}
		if stale {
			code = exitProblem
			fmt.Fprintf(&report, "To write the files, run:\n  bahamas sync%s\n", quoted(args))
		}
		return report.String(), code, nil
	})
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
