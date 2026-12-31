package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/adapter"
	"go.nassau-records.de/bahamas/internal/binding"
	"go.nassau-records.de/bahamas/internal/gitsource"
	"go.nassau-records.de/bahamas/internal/project"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// initJob is what init is asked to do. The paths in job are those in the source.
type initJob struct {
	job
	git, ref string
	prompt   bool
}

func parseInit(args []string) (initJob, error) {
	var j initJob
	set := flag.NewFlagSet("", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.StringVar(&j.git, "git", "", "")
	set.StringVar(&j.ref, "ref", "", "")
	set.StringVar(&j.process, "process", "", "")
	set.StringVar(&j.binding, "binding", "", "")
	set.StringVar(&j.out, "out", ".", "")
	set.BoolVar(&j.prompt, "prompt", false, "")
	set.StringVar(&j.checkout, "source", "", "")
	set.BoolVar(&j.offline, "offline", false, "")
	j.choices(set)
	if err := set.Parse(args); err != nil {
		return j, err
	}
	if set.NArg() > 0 {
		return j, errors.New("there is an argument without a name") // it may be an address with a token
	}
	var wrong error
	set.Visit(func(f *flag.Flag) {
		forPrompt := f.Name == "source" || f.Name == "offline"
		switch {
		case f.Name == "out" || f.Name == "prompt":
		case j.prompt && !forPrompt:
			wrong = fmt.Errorf("--%s cannot be used with --prompt", f.Name)
		case !j.prompt && forPrompt:
			wrong = fmt.Errorf("--%s is only for --prompt", f.Name)
		case f.Name == "source" && j.checkout == "":
			wrong = errors.New("--source needs a directory")
		}
	})
	switch {
	case wrong != nil:
		return j, wrong
	case j.checkout != "" && j.offline:
		return j, errors.New("--offline cannot be used with --source, which contacts no server either")
	case !j.prompt && j.git == "":
		return j, errors.New("--git URL is missing")
	case !j.prompt && j.binding == "":
		return j, errors.New("--binding FILE is missing")
	}
	return j, nil
}

func runInit(args []string, stdout, stderr io.Writer) int {
	j, err := parseInit(args)
	if errors.Is(err, flag.ErrHelp) {
		return write(stdout, stderr, usage)
	}
	if err != nil {
		return fail(stderr, "init: "+err.Error()+"; see bahamas help")
	}
	if j.prompt {
		text, warnings, err := promptFor(j.job)
		warn(stderr, warnings)
		if err != nil {
			return fail(stderr, "init --prompt stopped:\n"+err.Error())
		}
		return write(stdout, stderr, text)
	}
	report, code, err := j.create(stderr)
	if err != nil {
		return fail(stderr, "init stopped, and nothing was written:\n"+err.Error())
	}
	return max(code, write(stdout, stderr, report))
}

// create writes the manifest and does what the first upgrade does.
func (j initJob) create(stderr io.Writer) (report string, code int, err error) {
	if err := checkRoot(j.out); err != nil {
		return "", 0, err
	}
	for _, name := range []string{project.ManifestName, project.LockName} {
		if _, err := os.Lstat(filepath.Join(j.out, name)); err == nil {
			return "", 0, fmt.Errorf("there is a %s already; to take a newer process, run bahamas upgrade", name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", 0, err
		}
	}
	checkout, err := gitsource.Checkout(j.out)
	if err != nil {
		return "", 0, err
	}
	if root, err := checkout.IsRoot(); err != nil {
		return "", 0, err
	} else if !root {
		return "", 0, fmt.Errorf("%s is not the root of a Git checkout", filepath.ToSlash(j.out))
	}

	found, err := target.FindInstructions(j.out)
	if err != nil {
		return "", 0, err
	}
	var chosen strings.Builder
	choose := func(key, value, origin string) { fmt.Fprintf(&chosen, "  %s: %s, %s\n", key, value, origin) }
	from := "from --target"
	if len(j.targets) == 0 {
		from = "because of the files above"
		if j.targets, err = target.Choose(j.out, found); err != nil {
			return "", 0, err
		}
		if len(j.targets) == 0 {
			return "", 0, fmt.Errorf("no instruction file here says which target fits; name one with --target: %s", strings.Join(target.Names, ", "))
		}
	}
	slices.Sort(j.targets)
	choose("targets", strings.Join(j.targets, ", "), from)
	given := func(key string, value *string, fallback string) {
		if *value == "" && fallback != "" {
			*value = fallback
			choose(key, *value, "by default")
		} else if *value != "" {
			choose(key, *value, "from --"+strings.TrimPrefix(key, "source."))
		}
	}
	given("profile", &j.profile, "")
	given("source.git", &j.git, "")
	given("source.ref", &j.ref, "main")
	given("source.process", &j.process, "process")
	given("source.binding", &j.binding, "")
	for _, dir := range j.overlays {
		choose("source.overlays", dir, "from --overlay")
	}

	settings := project.Settings{Targets: j.targets, Profile: j.profile, Source: project.Source{
		Git: j.git, Ref: j.ref, Process: j.process, Binding: j.binding, Overlays: j.overlays,
	}}
	manifest, _, err := project.NewManifest(settings)
	if err != nil {
		return "", 0, wrongArguments(err)
	}
	r := &repository{root: j.out, manifest: manifest}
	tree, commit, err := r.newest()
	if err != nil {
		return "", 0, err
	}
	if settings.Params, err = j.parameters(tree, checkout, choose); err != nil {
		return "", 0, err
	}
	var text string
	if r.manifest, text, err = project.NewManifest(settings); err != nil {
		return "", 0, wrongArguments(err)
	}
	l, err := r.load(tree, commit)
	if err != nil {
		return "", 0, err
	}
	for _, name := range j.targets {
		file := targetProcess(l.process, l.binding).Path(name)
		if name == target.AgentsMD {
			continue // only a part of it is written
		}
		if _, exists, err := r.read(file); err != nil {
			return "", 0, err
		} else if exists {
			return "", 0, fmt.Errorf("there is a %s already, and bahamas would replace all of it. Look at what it says, and then move it or delete it", file)
		}
	}
	first, _ := describeUpgrade(nil, l.lock)
	written, code, err := r.install(l, stderr, newOutput(target.File{Path: project.ManifestName, Want: text}, "", false))
	if err != nil {
		return "", 0, err
	}
	return describeInstructions(found) + "Chosen for " + project.ManifestName + ":\n" + chosen.String() + "\n" + first + written + j.next(found), code, nil
}

func wrongArguments(err error) error {
	return fmt.Errorf("%s would be wrong with these arguments:\n%w", project.ManifestName, err)
}

// parameters returns the parameters that the manifest needs: those from the arguments, and those that an
// adapter lets init read from the checkout, unless they apply anyway.
func (j initJob) parameters(tree fs.FS, checkout *gitsource.Repo, choose func(key, value, origin string)) (map[string]map[string]string, error) {
	known, err := binding.Params(tree, j.binding, vocab.Builtin())
	if err != nil {
		return nil, err
	}
	var defects []string
	for _, name := range slices.Sorted(maps.Keys(j.params)) {
		if _, ok := known[name]; !ok {
			defects = append(defects, fmt.Sprintf("--param %s: the binding %s has no such parameter; it has %s",
				name, j.binding, strings.Join(slices.Sorted(maps.Keys(known)), ", ")))
		}
	}
	params := map[string]map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(known)) {
		p := known[name]
		value, given := j.params[name]
		origin := "from --param"
		if !given && p.Detect == "" {
			continue
		}
		var err error
		if !given {
			value, origin, err = detect(checkout, p.Detect)
		}
		switch {
		case p.Unnamed && (err != nil || value != p.Value):
			what := fmt.Sprintf("it is %s, %s", value, origin)
			if err != nil {
				what = fmt.Sprintf("%s. If it is %s, say so with --param %s=%s", err, p.Value, name, p.Value)
			}
			defects = append(defects, fmt.Sprintf(
				"%s has to be %s: %s. Another value cannot be set, because the binding %s does not name the adapter. It needs these lines: git = \"builtin:git\" in [adapters], and workspace = \"git\" in [bind]",
				name, p.Value, what, j.binding))
			continue
		case err != nil:
			defects = append(defects, fmt.Sprintf("%s is not known: %s. Name it with --param %s=VALUE", name, err, name))
			continue
		case value == p.Value:
			choose(name, value, origin+"; it applies without a line in the manifest")
			continue
		case p.Value != "":
			origin += "; without it, " + p.Value + " would apply"
		}
		choose(name, value, origin)
		alias, short, _ := strings.Cut(name, ".")
		if params[alias] == nil {
			params[alias] = map[string]string{}
		}
		params[alias][short] = value
	}
	if len(defects) > 0 {
		return nil, errors.New(strings.Join(defects, "\n"))
	}
	return params, nil
}

// detect reads a parameter from the checkout and says where it was.
func detect(checkout *gitsource.Repo, what string) (value, origin string, err error) {
	if what == adapter.RemotePath {
		value, err = checkout.RemotePath()
		return value, "from the address of the remote origin", err
	}
	value, err = checkout.DefaultBranch()
	return value, "from refs/remotes/origin/HEAD", err
}

func describeInstructions(found []target.Instructions) string {
	if len(found) == 0 {
		return "No instruction files were found.\n\n"
	}
	var b strings.Builder
	b.WriteString("Instruction files:\n")
	for _, f := range found {
		if f.Dir {
			fmt.Fprintf(&b, "  %s: %d bytes in files: %d\n", f.Path, f.Bytes, f.Files)
		} else {
			fmt.Fprintf(&b, "  %s: %d bytes\n", f.Path, f.Bytes)
		}
	}
	return b.String() + "\n"
}

// next names the second command, if there is something to divide.
func (j initJob) next(found []target.Instructions) string {
	if len(found) == 0 {
		return ""
	}
	command := []string{"init", "--prompt"}
	if j.out != "." {
		command = append(command, "--out", j.out)
	}
	return "\nThe old instructions still say in their own words how work is done. This prints a prompt for an agent that divides them:\n  bahamas" + quoted(command) + "\n"
}
