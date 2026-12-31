package cli

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/claudesettings"
	"go.nassau-records.de/bahamas/internal/project"
	"go.nassau-records.de/bahamas/internal/target"
)

func runCheck(args []string, stdout, stderr io.Writer) int {
	return runJob("check", args, stdout, stderr, "stopped", func(j job) (result, error) {
		if j.process == "" {
			return j.checkLocked()
		}
		outputs, warnings, err := j.compile()
		if err != nil {
			return result{}, err
		}
		f := findings{}
		f.compare(outputs)
		return f.result("bahamas sync"+quoted(args), "", warnings), nil
	})
}

// checkLocked compares a repository with its manifest and its lock.
func (j job) checkLocked() (result, error) {
	r, err := openLocked(j.out, orArguments)
	if err != nil {
		return result{}, err
	}
	if other := r.otherSource(); other != "" {
		// The lock belongs to something else, so comparing more would say nothing.
		return result{report: other + ".\n", code: exitProblem}, nil
	}
	f := findings{}
	if changed := r.manifest.Changed(r.lock.Settings); len(changed) > 0 {
		f.differs("%s in %s and in %s are not the same.\n\n", strings.Join(changed, " and "), project.ManifestName, project.LockName)
	}

	var warnings []string
	if j.digestsOnly {
		if err := f.compareDigests(r); err != nil {
			return result{}, err
		}
	} else {
		ref := r.manifest.Source.Ref
		tree, from, err := r.lockedTree(j)
		contained := true
		if err == nil && !j.offline {
			contained, err = from.Contains(ref, r.lock.Commit)
		}
		if err != nil {
			hint := ""
			if j.checkout == "" {
				hint = "To read the commit from a clone of the source, use --source DIR. "
				if !j.offline {
					hint += "To use only what an earlier run has fetched, use --offline. "
				}
			}
			return result{}, fmt.Errorf("%w\n%sWithout the source, --digests-only compares with the lock alone", err, hint)
		}
		if !contained {
			f.notContained(r.lock.Commit, ref, j.checkout)
		}
		l, err := r.loadLocked(tree)
		if err != nil {
			return result{}, err
		}
		c, err := r.compile(l)
		if err != nil {
			return result{}, err
		}
		warnings = c.warnings
		f.compare(c.outputs)
		f.wired(c.packages, c.others)
		if j.offline {
			fmt.Fprintf(&f.text, "With --offline it was not tested whether %q of the source contains the commit in %s.\n", ref, project.LockName)
		}
	}

	var again []string
	if j.checkout != "" {
		again = append(again, "--source", j.checkout)
	}
	if j.offline {
		again = append(again, "--offline")
	}
	if j.out != "." {
		again = append(again, "--out", j.out)
	}
	versions := fmt.Sprintf("This is bahamas %s; %s was written by %s.", thisVersion(), project.LockName, r.lock.Bahamas)
	if thisVersion() != r.lock.Bahamas {
		versions += " Another version can compile differently."
	}
	return f.result("bahamas sync"+quoted(again), versions+"\n", warnings), nil
}

// findings is the report of check while it is being written.
type findings struct {
	text  strings.Builder
	found bool // something is not as it should be
	stale bool // and sync can change that
	other bool // an output has another content
}

func (f *findings) differs(format string, args ...any) {
	fmt.Fprintf(&f.text, format, args...)
	f.found, f.stale = true, true
}

// notContained says that the locked commit is not in the history of ref. sync cannot change that.
func (f *findings) notContained(commit, ref, checkout string) {
	fetch := ""
	if checkout != "" {
		fetch = " If it is there already, fetch in the clone that --source names."
	}
	fmt.Fprintf(&f.text, "%q of the source does not contain the commit %s, which is in %s. Merge the commit into %q of the source, or run bahamas upgrade.%s\n\n",
		ref, commit, project.LockName, ref, fetch)
	f.found = true
}

func (f *findings) current(path string) { fmt.Fprintf(&f.text, "%s is current.\n", path) }

func (f *findings) todo(file target.File) {
	if file.Todo == "" {
		return
	}
	fmt.Fprintf(&f.text, "\nTo do by hand: %s\n\n", file.Todo)
	f.found = true
	// After the markers are there, sync has to write between them. It does nothing about a file that is
	// left over, which has no part.
	f.stale = f.stale || file.Blocked && file.Part != ""
}

// compare compares the files with what was compiled.
func (f *findings) compare(outputs []output) {
	for _, o := range outputs {
		switch {
		case o.Blocked:
		case !o.found:
			f.differs("%s does not exist.\n\n", o.Path)
		case !o.same && o.packaged:
			f.differs("%s does not have the content that belongs there.\n\n", o.Path)
		case !o.same && o.Path == claudesettings.Path:
			f.differs("%s does not have the current entries of bahamas.\n\n", o.Path)
		case !o.same && o.Path == project.LockName:
			f.differs("%s is not what sync would write:\n%s\n", o.Path, o.Diff(o.disk))
		case !o.same:
			f.differs("%s is not what the source compiles to:\n%s\n", o.Path, o.Diff(o.disk))
			f.other = true
		case o.packaged:
		default:
			f.current(o.Path)
		}
		f.todo(o.File)
	}
}

// compareDigests compares the files with the digests in the lock. It needs no source.
func (f *findings) compareDigests(r *repository) error {
	l := r.lock
	p := target.Process{Name: l.Process.Name, Version: l.Process.Version, Output: l.Process.Output, Binding: l.Binding.Name}
	more := maps.Clone(l.Outputs)
	for _, name := range r.manifest.Targets {
		file, err := target.Plan(name, p, false, r.read) // without a text, so only for the place and what is to do
		if err != nil {
			return err
		}
		disk, found, err := r.read(file.Path)
		if err != nil {
			return err
		}
		digest, known := l.Outputs[file.Path]
		delete(more, file.Path)
		if !known {
			f.differs("%s is not in [outputs] of %s.\n\n", file.Path, project.LockName)
		}
		switch {
		case file.Blocked:
		case !found:
			f.differs("%s does not exist.\n\n", file.Path)
		case !known:
		case project.Digest([]byte(file.OwnedIn(disk))) != digest:
			f.differs("%s does not have the digest in %s.\n\n", file.Path, project.LockName)
			f.other = true
		default:
			f.current(file.Path)
		}
		f.todo(file)
	}
	if err := f.compareInstalled(r, more); err != nil {
		return err
	}
	for _, path := range slices.Sorted(maps.Keys(more)) {
		f.differs("%s is in [outputs] of %s, but no target writes it.\n\n", path, project.LockName)
	}
	left, err := target.Leftovers(p, r.manifest.Targets, r.earlier(), r.read)
	if err != nil {
		return err
	}
	for _, file := range left {
		f.todo(file)
	}
	and := ""
	if len(l.Packages) > 0 {
		and = " and the signatures of the packages"
	}
	fmt.Fprintf(&f.text, "Only the digests in the lock%s were compared. Whether the lock itself is right, only the check with the source finds out.\n", and)
	return nil
}

// result ends the report. sync is the command that writes the files, versions a line about bahamas for
// the case that an output has another content.
func (f *findings) result(sync, versions string, warnings []string) result {
	if f.other {
		f.text.WriteString(versions)
	}
	if f.stale {
		fmt.Fprintf(&f.text, "To write the files, run:\n  %s\n", sync)
	}
	code := exitOK
	if f.found {
		code = exitProblem
	}
	return result{f.text.String(), code, warnings}
}
