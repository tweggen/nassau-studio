package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/adapter"
	"go.nassau-records.de/bahamas/internal/binding"
	"go.nassau-records.de/bahamas/internal/gitsource"
	"go.nassau-records.de/bahamas/internal/project"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// thisVersion is what a lock records. Tests replace it.
var thisVersion = func() string {
	info, _ := debug.ReadBuildInfo()
	return moduleVersion(info)
}

// repository is a repository with a manifest.
type repository struct {
	root     string
	settings *project.Settings
	lock     *project.Lock // nil if there is none yet
	lockText string
}

// openRepository reads the manifest and the lock in root. instead is what a command can do without a
// manifest.
func openRepository(root, instead string) (*repository, error) {
	if err := checkRoot(root); err != nil {
		return nil, err
	}
	r := &repository{root: root}
	var err error
	if r.settings, err = project.ReadManifest(root); err != nil {
		return nil, err
	}
	if r.settings == nil {
		return nil, fmt.Errorf("%s does not exist; create it%s", filepath.ToSlash(filepath.Join(root, project.ManifestName)), instead)
	}
	r.lock, r.lockText, err = project.ReadLock(root)
	return r, err
}

// openCache returns the cached copy of the source.
func (r *repository) openCache() (*gitsource.Repo, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("there is no directory for the cache: %w", err)
	}
	return gitsource.Cached(filepath.Join(dir, "bahamas", "git"), r.settings.Source.Git)
}

// loaded is a process and a binding from one commit, and the lock that belongs to them.
type loaded struct {
	process *source.Process
	binding *binding.Binding
	lock    project.Lock // without outputs
}

func (r *repository) load(tree *gitsource.Tree, commit string) (*loaded, error) {
	in := func(err error) error {
		with := ""
		if len(r.settings.Params) > 0 {
			with = ", with [params] of " + project.ManifestName
		}
		return fmt.Errorf("in commit %s of the source%s:\n%w", commit, with, err)
	}
	src := r.settings.Source
	dir, err := fs.Sub(tree, src.Process)
	if err != nil {
		return nil, in(err)
	}
	v := vocab.Builtin()
	processFiles, bindingFiles := project.NewRecorder(dir), project.NewRecorder(tree)
	p, err := source.Load(processFiles, src.Process, v)
	if err != nil {
		return nil, in(err)
	}
	b, err := binding.LoadFS(bindingFiles, src.Binding, r.settings.Overrides(), v)
	if err != nil {
		return nil, in(err)
	}
	adapters := map[string]string{}
	for name, ref := range b.Adapters {
		adapters[name] = project.Builtin
		if !strings.HasPrefix(ref, adapter.BuiltinPrefix) {
			adapters[name] = bindingFiles.Digests[path.Join(path.Dir(src.Binding), ref, adapter.FileName)]
		}
	}
	return &loaded{p, b, project.Lock{
		Bahamas:  thisVersion(),
		Settings: *r.settings,
		Commit:   commit,
		Process:  project.Process{Name: p.Name, Version: p.Version, Output: p.Output, Digest: processFiles.All()},
		Binding:  project.Binding{Name: b.Name, Digest: bindingFiles.Digests[src.Binding]},
		Adapters: adapters,
	}}, nil
}

// outputs returns the files of the targets, what is left over from others, and the lock, which
// comes last.
func (r *repository) outputs(l *loaded) ([]output, []string, error) {
	outputs, warnings, err := compileFor(l.process, l.binding, r.settings.Targets, r.settings.Tags, r.root, false)
	if err != nil {
		return nil, nil, err
	}
	next := l.lock
	next.Outputs = map[string]string{}
	for _, o := range outputs {
		next.Outputs[o.Path] = project.Digest([]byte(o.Owned()))
	}

	if r.lock != nil {
		// A new version of bahamas alone is no reason to write the lock.
		same := next
		same.Bahamas = r.lock.Bahamas
		if (target.File{Want: same.String()}).Current(r.lockText) {
			next = same
		}
	}
	left, err := target.Leftovers(targetProcess(l.process, l.binding), r.settings.Targets, r.earlier(), r.read)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range left {
		outputs = append(outputs, output{File: f, found: true})
	}
	lock := target.File{Path: project.LockName, Want: next.String()}
	return append(outputs, output{lock, r.lockText, r.lock != nil}), warnings, nil
}

// earlier returns the files that the lock knows.
func (r *repository) earlier() []string {
	if r.lock == nil {
		return nil
	}
	return append(slices.Collect(maps.Keys(r.lock.Outputs)), r.lock.Process.Output)
}

func (r *repository) read(path string) (string, bool, error) { return target.Read(r.root, path) }

// openLocked opens a repository with a manifest and a lock.
func openLocked(root string) (*repository, error) {
	r, err := openRepository(root, ", or name a process and a binding with --process, --binding and --target")
	if err == nil && r.lock == nil {
		err = fmt.Errorf("there is no %s yet; run bahamas upgrade", project.LockName)
	}
	return r, err
}

// otherSource is what a command says if the manifest names another source than the lock.
const otherSource = "[source] in " + project.ManifestName + " is not the one in " + project.LockName + "; run bahamas upgrade"

func (r *repository) otherSource() bool { return r.lock.Source != r.settings.Source }

// lockedTree returns the files of the commit in the lock, and the repository that has them: the clone
// that j names, or the cache.
func (r *repository) lockedTree(j job) (*gitsource.Tree, *gitsource.Repo, error) {
	var from *gitsource.Repo
	var err error
	if j.checkout != "" {
		from, err = gitsource.Checkout(j.checkout)
	} else {
		from, err = r.openCache()
	}
	if err != nil {
		return nil, nil, err
	}
	if j.offline {
		from = from.Offline()
	}
	tree, err := from.Tree(r.lock.Commit)
	return tree, from, err
}

// compileLocked compiles the files of the commit in the lock.
func (r *repository) compileLocked(tree *gitsource.Tree) ([]output, []string, error) {
	l, err := r.load(tree, r.lock.Commit)
	if err != nil {
		return nil, nil, err
	}
	if changed := changedSource(*r.lock, l.lock); len(changed) > 0 {
		return nil, nil, fmt.Errorf("the files of commit %s do not have the digests in %s: %s. Either the lock was edited, or this is not the source it was made from. Restore the lock, or run bahamas upgrade",
			r.lock.Commit, project.LockName, strings.Join(changed, ", "))
	}
	return r.outputs(l)
}

// changedSource names the parts of the source whose digests differ.
func changedSource(a, b project.Lock) []string {
	var names []string
	if a.Process.Digest != b.Process.Digest {
		names = append(names, "process")
	}
	if a.Binding.Digest != b.Binding.Digest {
		names = append(names, "binding")
	}
	if !maps.Equal(a.Adapters, b.Adapters) {
		names = append(names, "adapters")
	}
	return names
}

func runUpgrade(args []string, stdout, stderr io.Writer) int {
	set := flag.NewFlagSet("", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	root := set.String("out", ".", "")
	major := set.Bool("major", false, "")
	err := set.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return write(stdout, stderr, usage)
	}
	if err == nil && set.NArg() > 0 {
		err = fmt.Errorf("unexpected argument %q", set.Arg(0))
	}
	if err != nil {
		return fail(stderr, "upgrade: "+err.Error()+"; see bahamas help")
	}

	stopped := func(err error) int { return fail(stderr, "upgrade stopped, and nothing was written:\n"+err.Error()) }
	r, err := openRepository(*root, "")
	if err != nil {
		return stopped(err)
	}
	from, err := r.openCache()
	if err != nil {
		return stopped(err)
	}
	commit, err := from.Latest(r.settings.Source.Ref)
	if err != nil {
		return stopped(err)
	}
	tree, err := from.Tree(commit)
	if err != nil {
		return stopped(err)
	}
	l, err := r.load(tree, commit)
	if err != nil {
		return stopped(err)
	}
	what, newMajor := describeUpgrade(r.lock, l.lock)
	if newMajor && !*major {
		return max(exitProblem, write(stdout, stderr, what+"This is a new major version, so nothing was written. Read what it changes, and then run:\n  bahamas upgrade --major\n"))
	}
	outputs, warnings, err := r.outputs(l)
	if err != nil {
		return stopped(err)
	}
	warn(stderr, warnings)
	report, code, err := writeOutputs(*root, outputs)
	if err != nil {
		return stopped(err)
	}
	return max(code, write(stdout, stderr, what+report))
}

// describeUpgrade says in a sentence what the source has now, and whether it is a new major version.
func describeUpgrade(old *project.Lock, now project.Lock) (text string, newMajor bool) {
	name := func(l project.Lock) string {
		return fmt.Sprintf("%s %s (commit %.12s)", l.Process.Name, l.Process.Version, l.Commit)
	}
	switch {
	case old == nil:
		return fmt.Sprintf("The first version here is %s.\n", name(now)), false
	case old.Process.Name != now.Process.Name:
		// Their versions have nothing to do with each other.
		return fmt.Sprintf("Another process: from %s to %s.\n", name(*old), name(now)), false
	case old.Commit == now.Commit && old.Process.Version == now.Process.Version:
		return fmt.Sprintf("%s is the newest.\n", name(now)), false
	}
	text = fmt.Sprintf("From %s to %s.\n", name(*old), name(now))
	by := project.CompareVersions(old.Process.Version, now.Process.Version)
	if by < 0 {
		text += "The version is older than before.\n"
	}
	return text, by == 3
}
