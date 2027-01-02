package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/binding"
	"go.nassau-records.de/bahamas/internal/claudefiles"
	"go.nassau-records.de/bahamas/internal/claudesettings"
	"go.nassau-records.de/bahamas/internal/gitsource"
	"go.nassau-records.de/bahamas/internal/project"
	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/wiring"
)

// What the packages write is below this directory, and no target writes there.
const claudeDir = ".claude/"

// readPackages reads the packages of the adapters that the binding uses, sorted by name. Nothing is read
// if the manifest does not ask for it.
func (r *repository) readPackages(tree fs.FS, b *binding.Binding) ([]*wiring.Package, error) {
	if len(r.manifest.Wiring) == 0 {
		return nil, nil
	}
	names := map[string]string{} // of the adapters, by directory: a binding can use one under two names
	for ref, name := range b.Used {
		names[path.Join(path.Dir(r.manifest.Source.Binding), ref)] = name
	}
	var packages []*wiring.Package
	for _, dir := range slices.Sorted(maps.Keys(names)) {
		sub, err := fs.Sub(tree, dir)
		if err != nil {
			return nil, err
		}
		found, err := wiring.Load(sub, dir, names[dir])
		if err != nil {
			return nil, err
		}
		packages = append(packages, found...)
	}
	for _, harness := range r.manifest.Wiring {
		if !slices.ContainsFunc(packages, func(p *wiring.Package) bool { return p.Harness == harness }) {
			return nil, fmt.Errorf("wiring in %s names %s, but no adapter that [bind] of the binding %s names has a package for it",
				project.ManifestName, harness, b.Name)
		}
	}
	slices.SortStableFunc(packages, func(a, b *wiring.Package) int { return strings.Compare(a.Name, b.Name) })
	return packages, nil
}

// checkSigners tests that the manifest has a key for each of the packages and for nothing else.
func (r *repository) checkSigners(packages []string) error {
	var defects []string
	for _, name := range packages {
		if _, ok := r.manifest.Signers[name]; !ok {
			defects = append(defects, fmt.Sprintf("signers.%s is missing in %s; the package %s is only used if you name the key that signs it",
				name, project.ManifestName, name))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(r.manifest.Signers)) {
		if !slices.Contains(packages, name) {
			defects = append(defects, fmt.Sprintf("signers.%s in %s is for a package that is not used; remove it", name, project.ManifestName))
		}
	}
	if len(defects) > 0 {
		return errors.New(strings.Join(defects, "\n"))
	}
	return nil
}

// verify reports the packages without a valid signature, and those that cannot be used together.
func (r *repository) verify(packages []*wiring.Package) error {
	var defects []string
	for _, p := range packages {
		if err := p.Verify(r.manifest.Signers[p.Name]); err != nil {
			defects = append(defects, fmt.Sprintf("%s of the package %s %v", wiring.SignatureName, p.Name, err))
		}
	}
	if len(defects) > 0 {
		return errors.New(strings.Join(defects, "\n"))
	}
	_, err := claudefiles.Files(packages)
	return err
}

func packageNames(packages []*wiring.Package) []string {
	var names []string
	for _, p := range packages {
		names = append(names, p.Name)
	}
	return names
}

// wire returns what the packages need in the repository and what a person has to do for them, and the
// hooks of others there. broken are the packages that are used too, but whose content is not known, so
// nothing is said about what may belong to them.
func (r *repository) wire(packages []*wiring.Package, broken []string) (outputs []output, others []claudesettings.Entry, err error) {
	used := len(packages)+len(broken) > 0
	// Without wiring, the files of others are not our business, so one that cannot be read is no error.
	// Only what an earlier wiring has left is looked for.
	strict := used || r.lock != nil && len(r.lock.Wiring) > 0
	todo := func(path, format string, args ...any) {
		o := output{File: target.File{Path: path, Blocked: true, Todo: fmt.Sprintf(format, args...)}, found: true}
		if !slices.Contains(outputs, o) {
			outputs = append(outputs, o)
		}
	}

	repo := os.DirFS(r.root)
	compared, err := claudefiles.Compare(repo, packages)
	if err != nil && strict {
		return nil, nil, err
	} else if err == nil {
		for _, f := range compared.Files {
			outputs = append(outputs, output{
				File: target.File{Path: f.Path, Want: string(f.Data)}, disk: string(f.Disk), found: f.Found, same: f.Current(), packaged: true,
			})
		}
		for _, name := range compared.Extra {
			todo(name, "delete or move %s. It is in a directory that belongs to bahamas, but to no package.", name)
		}
		for _, u := range compared.Unused {
			if len(broken) > 0 && (u.Package == "" || slices.Contains(broken, u.Package)) {
				continue
			}
			todo(u.Dir, "delete the directory %s. Bahamas has written it, and no package needs it any more.", u.Dir)
		}
	}

	text, found, err := claudefiles.ReadFile(repo, claudesettings.Path)
	var settings *claudesettings.Result
	if err == nil {
		settings, err = claudesettings.Plan(string(text), found, packages)
	}
	if err != nil {
		if strict {
			return nil, nil, err
		}
		return outputs, nil, nil
	}
	same := settings.Current || len(broken) > 0
	if !same || found && used {
		outputs = append(outputs, output{File: target.File{Path: claudesettings.Path, Want: settings.Text}, disk: string(text), found: found, same: same})
	}
	if !used {
		return outputs, nil, nil
	}
	if settings.DisableAllHooks {
		todo(claudesettings.Path, "remove disableAllHooks from %s. With it, no hook of a package runs.", claudesettings.Path)
	}

	const ignoreFile = ".gitignore"
	text, _, err = claudefiles.ReadFile(repo, ignoreFile)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range packages {
		for _, name := range p.Generates {
			if hasLine(string(text), name) {
				continue
			}
			what := "the file and nobody may commit it"
			if strings.Contains(name, "*") {
				what = "files with such names and nobody may commit them"
			}
			todo(ignoreFile, "add this line to %s, because a hook writes %s:\n\n/%s", ignoreFile, what, name)
		}
	}
	return outputs, settings.Others, nil
}

// hasLine reports whether a .gitignore has a path as a line of its own. It compares text, also if the path
// has a *, so a wider pattern does not count. Like git, it ignores a byte order mark, blanks at the end of a
// line, and CRLF.
func hasLine(text, name string) bool {
	for line := range strings.Lines(strings.TrimPrefix(text, "\ufeff")) {
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if strings.TrimPrefix(strings.TrimRight(line, " "), "/") == name {
			return true
		}
	}
	return false
}

// addIgnored adds what has to be done if git would leave a written file out of a commit. Without wiring,
// nobody asks git.
func (r *repository) addIgnored(c *compiled) error {
	if len(r.manifest.Wiring) == 0 {
		return nil
	}
	var paths []string
	for _, o := range c.outputs {
		if !o.Blocked {
			paths = append(paths, o.Path)
		}
	}
	ignored, err := gitsource.Ignored(r.root, paths)
	if err != nil || len(ignored) == 0 {
		return err
	}
	c.outputs = append(c.outputs, output{File: target.File{Path: ignored[0], Blocked: true, Todo: fmt.Sprintf(
		"make git accept these files, or they will be missing in every other checkout. git check-ignore -v says which line ignores one:\n\n%s",
		strings.Join(ignored, "\n"))}, found: true})
	return nil
}

// older names the packages that are older than those in the repository, because a signature does not show
// that.
func (r *repository) older(packages []*wiring.Package) (string, error) {
	var b strings.Builder
	for _, p := range packages {
		have, err := claudefiles.Read(os.DirFS(r.root), p.Name)
		if err != nil {
			return "", err
		}
		if have.Package != nil && project.CompareVersions(have.Package.Version, p.Version) < 0 {
			fmt.Fprintf(&b, "The package %s is older than before: %s instead of %s.\n", p.Name, p.Version, have.Package.Version)
		}
	}
	return b.String(), nil
}

// describeWired says what is wired. With programs, it also lists what runs, and what a machine needs.
func describeWired(packages []*wiring.Package, programs bool) string {
	var b strings.Builder
	for _, p := range packages {
		fmt.Fprintf(&b, "Wired for %s: the package %s %s.\n", p.Harness, p.Name, p.Version)
		if !programs {
			continue
		}
		listPrograms(&b, p)
		if p.Machine != "" {
			fmt.Fprintf(&b, "  each machine needs: %s\n", p.Machine)
		}
	}
	return b.String()
}

// listOthers lists the hooks of others. They are quoted, so that none can look like a line of the report.
func listOthers(others []claudesettings.Entry) string {
	if len(others) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Hooks of others in %s, which bahamas does not judge:\n", claudesettings.Path)
	for _, e := range others {
		fmt.Fprintf(&b, "  %s", syntax.Quote(e.Event))
		if e.Matcher != "" {
			fmt.Fprintf(&b, " for %s", syntax.Quote(e.Matcher))
		}
		what := e.Command
		if what == "" {
			what = "type " + e.Type
		}
		fmt.Fprintf(&b, ": %s\n", syntax.Quote(what))
	}
	return b.String()
}

// wired adds to the report of check what is wired.
func (f *findings) wired(packages []*wiring.Package, others []claudesettings.Entry) {
	f.text.WriteString(describeWired(packages, false))
	if len(others) > 0 {
		fmt.Fprintf(&f.text, "Hooks of others in %s, which bahamas does not judge: %d.\n", claudesettings.Path, len(others))
	}
}

// compareInstalled compares the packages in the repository with their signatures and with the digests in
// the lock. It takes the files that it looks at out of more.
func (f *findings) compareInstalled(r *repository, more map[string]string) error {
	names := slices.Sorted(maps.Keys(r.lock.Packages))
	if err := r.checkSigners(names); err != nil {
		return err
	}
	var packages []*wiring.Package
	var broken []string
	for _, name := range names {
		have, err := claudefiles.Read(os.DirFS(r.root), name)
		if err != nil {
			return err
		}
		for _, d := range have.Defects {
			f.differs("%s\n\n", d.Error())
		}
		p := have.Package
		if p == nil {
			broken = append(broken, name)
			for _, file := range have.Missing {
				f.differs("%s does not exist.\n\n", file)
			}
			fmt.Fprintf(&f.text, "Without its %s, nothing else about the package %s was compared.\n\n", wiring.FileName, name)
			continue
		}
		packages = append(packages, p)
		if len(have.Missing) > 0 || len(have.Defects) > 0 {
			continue // that is the cause of whatever else is wrong with the package
		}
		if err := p.Verify(r.manifest.Signers[name]); err != nil {
			f.differs("%s of the package %s %v.\n\n", wiring.SignatureName, name, err)
		} else if project.Digest([]byte(p.Text())) != r.lock.Packages[name] {
			f.differs("The package %s does not have the digest in %s.\n\n", name, project.LockName)
		}
	}

	outputs, others, err := r.wire(packages, broken)
	if err != nil {
		return err
	}
	for i, o := range outputs {
		if !o.packaged {
			continue
		}
		digest, known := r.lock.Outputs[o.Path]
		delete(more, o.Path)
		if !known {
			f.differs("%s is not in [outputs] of %s.\n\n", o.Path, project.LockName)
		}
		outputs[i].same = o.same && (!known || project.Digest([]byte(o.disk)) == digest)
	}
	if len(broken) > 0 {
		maps.DeleteFunc(more, func(name, _ string) bool { return strings.HasPrefix(name, claudeDir) })
	}
	f.compare(outputs)
	f.wired(packages, others)
	return nil
}
