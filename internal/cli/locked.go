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
	"go.nassau-records.de/bahamas/internal/claudesettings"
	"go.nassau-records.de/bahamas/internal/gitsource"
	"go.nassau-records.de/bahamas/internal/project"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/vocab"
	"go.nassau-records.de/bahamas/internal/wiring"
)

// thisVersion is what a lock records. Tests replace it.
var thisVersion = func() string {
	info, _ := debug.ReadBuildInfo()
	return moduleVersion(info)
}

// repository is a repository with a manifest.
type repository struct {
	root     string
	manifest *project.Manifest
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
	if r.manifest, err = project.ReadManifest(root); err != nil {
		return nil, err
	}
	if r.manifest == nil {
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
	return gitsource.Cached(filepath.Join(dir, "bahamas", "git"), r.manifest.Source.Git)
}

// loaded is a process, a binding and the packages from one commit, and the lock that belongs to them.
type loaded struct {
	process  *source.Process
	binding  *binding.Binding
	packages []*wiring.Package // verified
	lock     project.Lock      // without outputs
}

func (r *repository) load(tree *gitsource.Tree, commit string) (*loaded, error) {
	in := func(err error) error {
		with := ""
		if len(r.manifest.Params) > 0 {
			with = ", with [params] of " + project.ManifestName
		}
		return fmt.Errorf("in commit %s of the source%s:\n%w", commit, with, err)
	}
	src := r.manifest.Source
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
	overlays := map[string]*project.Recorder{}
	p, err = withOverlays(p, src.Overlays, func(dir string) (fs.FS, string) {
		files, err := fs.Sub(tree, dir)
		if err != nil {
			panic(err) // only for a path that the manifest cannot have
		}
		overlays[dir] = project.NewRecorder(files)
		return overlays[dir], dir
	}, v)
	if err != nil {
		return nil, in(err)
	}
	b, err := binding.LoadFS(bindingFiles, src.Binding, r.manifest.Overrides(), v)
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
	// Not from the recorder, which cannot list a directory.
	packages, err := r.readPackages(tree, b)
	if err != nil {
		return nil, in(err)
	}
	if err := r.checkSigners(packageNames(packages)); err != nil {
		return nil, err
	}
	if err := r.verify(packages); err != nil {
		return nil, in(err)
	}
	overlayDigests := map[string]string{}
	for dir, files := range overlays {
		overlayDigests[dir] = files.All()
	}
	digests := map[string]string{}
	for _, p := range packages {
		digests[p.Name] = project.Digest([]byte(p.Text()))
	}
	return &loaded{p, b, packages, project.Lock{
		Bahamas:  thisVersion(),
		Settings: r.manifest.Settings,
		Commit:   commit,
		Process:  project.Process{Name: p.Name, Version: p.Version, Output: p.Output, Digest: processFiles.All()},
		Binding:  project.Binding{Name: b.Name, Digest: bindingFiles.Digests[src.Binding]},
		Overlays: overlayDigests,
		Adapters: adapters,
		Packages: digests,
	}}, nil
}

// compiled is everything that a repository needs, compared with what it has.
type compiled struct {
	outputs  []output // the lock is the last file
	warnings []string
	packages []*wiring.Package
	others   []claudesettings.Entry
}

// compile returns the files of the targets, what is left over from others, the wiring, and the lock.
func (r *repository) compile(l *loaded) (*compiled, error) {
	tags, err := l.process.ProfileTags(r.manifest.Profile, r.manifest.Tags)
	if err != nil {
		return nil, err
	}
	outputs, warnings, err := compileFor(l.process, l.binding, r.manifest.Targets, tags, r.root, false)
	if err != nil {
		return nil, err
	}
	next := l.lock
	next.Outputs = map[string]string{}
	for _, o := range outputs {
		next.Outputs[o.Path] = project.Digest([]byte(o.Owned()))
	}
	wired, others, err := r.wire(l.packages, nil)
	if err != nil {
		return nil, err
	}
	for _, o := range wired {
		if o.packaged {
			next.Outputs[o.Path] = project.Digest([]byte(o.Want))
		}
	}

	if r.lock != nil {
		// A new version of bahamas alone is no reason to write the lock.
		same := next
		same.Bahamas = r.lock.Bahamas
		if (target.File{Want: same.String()}).Current(r.lockText) {
			next = same
		}
	}
	left, err := target.Leftovers(targetProcess(l.process, l.binding), r.manifest.Targets, r.earlier(), r.read)
	if err != nil {
		return nil, err
	}
	for _, f := range left {
		outputs = append(outputs, output{File: f, found: true})
	}
	lock := target.File{Path: project.LockName, Want: next.String()}
	outputs = append(append(outputs, wired...), newOutput(lock, r.lockText, r.lock != nil))
	return &compiled{outputs, warnings, l.packages, others}, nil
}

// earlier returns the files of targets that the lock knows.
func (r *repository) earlier() []string {
	if r.lock == nil {
		return nil
	}
	names := append(slices.Collect(maps.Keys(r.lock.Outputs)), r.lock.Process.Output)
	return slices.DeleteFunc(names, func(name string) bool { return strings.HasPrefix(name, claudeDir) })
}

func (r *repository) read(path string) (string, bool, error) { return target.Read(r.root, path) }

// orArguments is what sync and check can do without a manifest.
const orArguments = ", or name a process and a binding with --process, --binding and --target"

// openLocked opens a repository with a manifest and a lock.
func openLocked(root, instead string) (*repository, error) {
	r, err := openRepository(root, instead)
	if err == nil && r.lock == nil {
		err = fmt.Errorf("there is no %s yet; run bahamas upgrade", project.LockName)
	}
	return r, err
}

// otherSource says that the lock was made from something else than what the manifest names, or nothing
// if that is not so.
func (r *repository) otherSource() string {
	what := ""
	switch {
	case !r.lock.Source.Equal(r.manifest.Source):
		what = "[source]"
	case !slices.Equal(r.lock.Wiring, r.manifest.Wiring):
		what = "wiring"
	default:
		return ""
	}
	return fmt.Sprintf("%s in %s is not the one in %s; run bahamas upgrade", what, project.ManifestName, project.LockName)
}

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

// openSource opens a repository and reads the commit in its lock. It is for commands that can do nothing if
// the manifest names another source.
func openSource(j job, instead string) (*repository, *loaded, error) {
	r, err := openLocked(j.out, instead)
	if err != nil {
		return nil, nil, err
	}
	if other := r.otherSource(); other != "" {
		return nil, nil, errors.New(other)
	}
	tree, _, err := r.lockedTree(j)
	if err != nil {
		return nil, nil, err
	}
	l, err := r.loadLocked(tree)
	return r, l, err
}

// loadLocked reads the files of the commit in the lock.
func (r *repository) loadLocked(tree *gitsource.Tree) (*loaded, error) {
	l, err := r.load(tree, r.lock.Commit)
	if err != nil {
		return nil, err
	}
	if changed := changedSource(*r.lock, l.lock); len(changed) > 0 {
		return nil, fmt.Errorf("the files of commit %s do not have the digests in %s: %s. Either the lock was edited, or this is not the source it was made from. Restore the lock, or run bahamas upgrade",
			r.lock.Commit, project.LockName, strings.Join(changed, ", "))
	}
	return l, nil
}

// changedSource names the parts of the source whose digests differ.
func changedSource(a, b project.Lock) []string {
	var names []string
	if a.Process.Digest != b.Process.Digest {
		names = append(names, "process")
	}
	if !maps.Equal(a.Overlays, b.Overlays) {
		names = append(names, "overlays")
	}
	if a.Binding.Digest != b.Binding.Digest {
		names = append(names, "binding")
	}
	if !maps.Equal(a.Adapters, b.Adapters) {
		names = append(names, "adapters")
	}
	if !maps.Equal(a.Packages, b.Packages) {
		names = append(names, "packages")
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
	r, err := openRepository(*root, " with bahamas init")
	if err != nil {
		return stopped(err)
	}
	tree, commit, err := r.newest()
	if err != nil {
		return stopped(err)
	}
	l, err := r.load(tree, commit)
	if err != nil {
		return stopped(err)
	}
	what, newMajor := describeUpgrade(r.lock, l.lock)
	what += describeOverlays(r.lock, l.lock)
	if newMajor && !*major {
		if _, err := l.process.ProfileTags(r.manifest.Profile, r.manifest.Tags); err != nil {
			what += "For this version, " + project.ManifestName + " has to change: " + err.Error() + "\n"
		}
		return max(exitProblem, write(stdout, stderr, what+"This is a new major version, so nothing was written. Read what it changes, and then run:\n  bahamas upgrade --major\n"))
	}
	report, code, err := r.install(l, stderr)
	if err != nil {
		return stopped(err)
	}
	return max(code, write(stdout, stderr, what+report))
}

// newest returns the files of the newest commit of the source.
func (r *repository) newest() (*gitsource.Tree, string, error) {
	from, err := r.openCache()
	if err != nil {
		return nil, "", err
	}
	commit, err := from.Latest(r.manifest.Source.Ref)
	if err != nil {
		return nil, "", err
	}
	tree, err := from.Tree(commit)
	return tree, commit, err
}

// install compiles what was loaded and writes it, after the files in first, or writes nothing. It returns
// a report and the exit code.
func (r *repository) install(l *loaded, stderr io.Writer, first ...output) (string, int, error) {
	c, err := r.compile(l)
	if err != nil {
		return "", 0, err
	}
	if err := r.addIgnored(c); err != nil {
		return "", 0, err
	}
	older, err := r.older(l.packages)
	if err != nil {
		return "", 0, err
	}
	warn(stderr, c.warnings)
	report, code, err := writeOutputs(r.root, append(first, c.outputs...))
	return older + describeWired(l.packages, true) + listOthers(c.others) + report, code, err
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

// describeOverlays names the overlays that are not the same as in the old lock.
func describeOverlays(old *project.Lock, now project.Lock) string {
	if old == nil {
		return ""
	}
	var text strings.Builder
	all := maps.Clone(now.Overlays)
	maps.Copy(all, old.Overlays)
	for _, dir := range slices.Sorted(maps.Keys(all)) {
		before, had := old.Overlays[dir]
		after, has := now.Overlays[dir]
		switch {
		case !had:
			fmt.Fprintf(&text, "The overlay %s is new here.\n", dir)
		case !has:
			fmt.Fprintf(&text, "The overlay %s is not used any more.\n", dir)
		case before != after:
			fmt.Fprintf(&text, "The overlay %s has changed.\n", dir)
		}
	}
	return text.String()
}
