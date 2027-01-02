package wiring

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/tomlfile"
)

type file struct {
	Format    int        `toml:"format"`
	Name      string     `toml:"name"`
	Version   string     `toml:"version"`
	Files     []string   `toml:"files"`
	Generates []string   `toml:"generates"`
	Machine   *string    `toml:"machine"`
	Hook      []fileHook `toml:"hook"`
}

type fileHook struct {
	Event   string  `toml:"event"`
	Matcher *string `toml:"matcher"`
	Run     string  `toml:"run"`
	Timeout int     `toml:"timeout"`
}

// Parse reads a wiring.toml, wherever it lies; file is its name in errors. adapter is the name of
// the adapter that the package belongs to, or empty if it is not known. Of Contents the result has
// only wiring.toml. The error is a diag.Problems value.
func Parse(file string, data []byte, harness, adapter string) (*Package, error) {
	var problems diag.List
	p, _ := parse(file, data, harness, adapter, &problems)
	if err := problems.Err(); err != nil {
		return nil, err
	}
	return p, nil
}

// parse returns the package with its defects, or nil if the file is no valid TOML of this format.
func parse(name string, data []byte, harness, adapter string, problems *diag.List) (*Package, *reader) {
	checkText(name, data, problems)
	var f file
	var lines tomlfile.Lines
	err := tomlfile.CheckFormat(name, data, Format)
	if err == nil {
		lines, err = tomlfile.Decode(name, data, &f)
	}
	if err != nil {
		var defects diag.Problems
		if !errors.As(err, &defects) {
			defects = diag.Problems{{Pos: diag.Pos{File: name}, Message: err.Error()}}
		}
		for _, d := range defects {
			problems.Add(d.Pos, "%s", d.Message)
		}
		return nil, nil
	}

	r := &reader{lines, problems}
	if !syntax.IsWord(f.Name) || adapter != "" && f.Name != adapter {
		r.bad("name", "must be the name in adapter.toml")
	} else if isDevice(f.Name) {
		r.bad("name", "is %q, which %s", f.Name, errDevice)
	}
	if !syntax.IsVersion(f.Version) {
		r.bad("version", "must be a semantic version such as 1.0.0")
	}
	if len(f.Files) == 0 {
		r.bad("files", "is missing or empty")
	}
	r.paths("files", f.Files, checkFile)
	r.paths("generates", f.Generates, checkGenerated)
	p := &Package{
		Harness: harness, Name: f.Name, Version: f.Version,
		Files: slices.Sorted(slices.Values(f.Files)), Generates: f.Generates,
		Machine:  r.line(lines.Pos("machine"), "machine", f.Machine),
		Contents: map[string][]byte{FileName: data},
	}
	for _, skill := range p.Skills() {
		if want := path.Join(skillsDir, skill, skillFile); !slices.Contains(p.Files, want) {
			r.bad("files", "does not name %s, which every skill needs", want)
		}
	}
	for i, h := range f.Hook {
		p.Hooks = append(p.Hooks, r.hook(lines.Nth(i, "hook"), h, p))
	}
	return p, r
}

type reader struct {
	lines    tomlfile.Lines
	problems *diag.List
}

func (r *reader) bad(key, format string, args ...any) {
	r.badAt(r.lines.Pos(key), key, format, args...)
}

func (r *reader) badAt(pos diag.Pos, key, format string, args ...any) {
	r.problems.Add(pos, "%s %s", key, fmt.Sprintf(format, args...))
}

func (r *reader) paths(key string, names []string, check func(string) error) {
	spelled := map[string]string{} // files and directories by their lower-case path
	for i, name := range names {
		if err := check(name); err != nil {
			r.bad(key, "names %q, which %s", name, err)
			continue
		}
		if slices.Contains(names[:i], name) {
			r.bad(key, "names %s twice", name)
			continue
		}
		// Some file systems take two spellings for the same file or directory.
		for p := name; p != "."; p = path.Dir(p) {
			lower := strings.ToLower(p)
			if other, ok := spelled[lower]; ok && other != p {
				r.bad(key, "names %s and %s, which differ only in upper and lower case", other, p)
				break
			}
			spelled[lower] = p
		}
	}
}

// CheckPlaces reports why the name or a path of the package cannot be used in a repository. Load and Parse
// return no such package. This is for the code that decides where bytes go and what is executed, so that
// it does not depend on its callers.
func (p *Package) CheckPlaces() error {
	if !syntax.IsWord(p.Name) {
		return fmt.Errorf("a package cannot have the name %q", p.Name)
	}
	if isDevice(p.Name) {
		return fmt.Errorf("a package cannot have the name %q, which %w", p.Name, errDevice)
	}
	for _, name := range p.Files {
		if err := checkFile(name); err != nil {
			return fmt.Errorf("the package %s names the file %q, which %w", p.Name, name, err)
		}
	}
	for _, h := range p.Hooks {
		if !p.canRun(h.Run) {
			return fmt.Errorf("the package %s runs %q, which is none of its files below hooks/", p.Name, h.Run)
		}
	}
	return nil
}

func (p *Package) canRun(name string) bool {
	return strings.HasPrefix(name, hooksDir+"/") && slices.Contains(p.Files, name)
}

// checkFile reports why a path cannot be in files.
func checkFile(name string) error {
	if err := checkPath(name); err != nil {
		return err
	}
	parts := strings.Split(name, "/")
	for _, part := range parts {
		if strings.HasPrefix(part, ".") {
			return errors.New("has a part that starts with a dot")
		}
	}
	switch {
	case parts[0] == hooksDir && len(parts) == 2:
		// Bahamas puts its own files with these names beside the hooks.
		if strings.EqualFold(parts[1], FileName) || strings.EqualFold(parts[1], SignatureName) {
			return errors.New("has a name that is reserved for Bahamas")
		}
	case parts[0] == skillsDir && len(parts) >= 3:
	default:
		return errors.New("is neither hooks/<file> nor skills/<skill>/<path>")
	}
	return nil
}

// checkGenerated reports why a path cannot be in generates. It can end with *.tmp, for files whose names
// nobody knows in advance. Any other pattern could keep a file out of Git that has to be checked in, and
// without a directory the line in .gitignore could apply to all directories.
func checkGenerated(name string) error {
	if strings.Contains(name, "*") {
		start, ok := strings.CutSuffix(name, tempPattern)
		if !ok || strings.Contains(start, "*") {
			return fmt.Errorf("can have only one *, that of %s at its end", tempPattern)
		}
		if !strings.Contains(start, "/") {
			return errors.New("needs a directory in front of a name with a *")
		}
		name = start + "-.tmp" // one of the files, for the other rules; no device has a - in its name
	}
	if err := checkPath(name); err != nil {
		return err
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.EqualFold(part, ".git") {
			return errors.New("is in the directory of Git")
		}
	}
	lower := strings.ToLower(name)
	for _, p := range checkedIn {
		if lower == p || strings.HasPrefix(lower, p+"/") || strings.HasPrefix(p, lower+"/") {
			return fmt.Errorf("would keep %s out of Git, but that has to be checked in", p)
		}
	}
	return nil
}

// tempPattern is the only pattern that a path in generates can have.
const tempPattern = "*.tmp"

// checkPath reports what no path can have.
func checkPath(name string) error {
	for part := range strings.SplitSeq(name, "/") {
		switch {
		case part == "":
			return errors.New("is empty or has a / too many")
		case strings.ContainsFunc(part, isOther):
			return errors.New("has other characters than letters, digits, ., -, _ and /")
		case strings.HasSuffix(part, "."):
			// That is . and .., and Windows ignores a dot at the end of any other name.
			return errors.New("has a part that ends with a dot")
		case isDevice(part):
			return errDevice
		}
	}
	return nil
}

var errDevice = errors.New("Windows reserves for a device, also with an extension")

// isDevice reports whether Windows takes the name of a file or directory for a device, such as nul or
// Con.sh. Nobody can check out such a file there.
func isDevice(name string) bool {
	name, _, _ = strings.Cut(strings.ToLower(name), ".")
	switch name {
	case "con", "prn", "aux", "nul":
		return true
	}
	return len(name) == 4 && (name[:3] == "com" || name[:3] == "lpt") && '1' <= name[3] && name[3] <= '9'
}

func isOther(r rune) bool {
	return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' ||
		r == '.' || r == '-' || r == '_')
}

// line returns an optional text that stands on one line.
func (r *reader) line(pos diag.Pos, key string, s *string) string {
	if s == nil {
		return ""
	}
	if *s == "" {
		r.badAt(pos, key, "is empty; leave it out")
	} else if err := syntax.CheckPlain(*s); err != nil {
		r.badAt(pos, key, "%s", err)
	} else if at := strings.IndexFunc(*s, syntax.Misleads); at >= 0 {
		// The check of the bytes of the file does not see an escape such as \u202E.
		c, _ := utf8.DecodeRuneInString((*s)[at:])
		r.badAt(pos, key, misleading, c)
	}
	return *s
}

func (r *reader) hook(pos diag.Pos, f fileHook, p *Package) Hook {
	h := Hook{Event: f.Event, Matcher: r.line(pos, "hook.matcher", f.Matcher), Run: f.Run, Timeout: f.Timeout}
	if !slices.Contains(events, h.Event) {
		r.badAt(pos, "hook.event", "must be one of %s", strings.Join(events, ", "))
	}
	if !p.canRun(h.Run) {
		r.badAt(pos, "hook.run", "must be one of files, below hooks/")
	}
	if h.Timeout < 1 || h.Timeout > maxTimeout {
		r.badAt(pos, "hook.timeout", "is required and must be from 1 to %d seconds", maxTimeout)
	}
	if slices.ContainsFunc(p.Hooks, func(e Hook) bool {
		return e.Event == h.Event && e.Matcher == h.Matcher && e.Run == h.Run
	}) {
		r.badAt(pos, "hook", "runs the same file at the same event as an earlier one")
	}
	return h
}
