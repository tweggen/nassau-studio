package source

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/tomlfile"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// OverlayName is the file that makes a directory an overlay.
const OverlayName = "overlay.toml"

// Overlay is what is added to a process. It has passed all checks that need no other overlay.
type Overlay struct {
	Name   string
	Params map[string]string // stricter values than those of the process
	Parts  []*Node           // additions and sections, in the order of the files

	file string // for errors
}

type overlayFile struct {
	Format  int               `toml:"format"`
	Name    string            `toml:"name"`
	Process string            `toml:"process"`
	Files   []string          `toml:"files"`
	Params  map[string]string `toml:"params"`
}

// LoadOverlay reads the overlay in fsys for the process p. dir is how errors name that directory. The
// error is a diag.Problems value.
func LoadOverlay(fsys fs.FS, dir string, p *Process, v *vocab.Vocabulary) (*Overlay, error) {
	var problems diag.List
	file := path.Join(dir, OverlayName)
	data, err := fs.ReadFile(fsys, OverlayName)
	if err != nil {
		problems.Add(diag.Pos{File: file}, "%s", reason(err))
		return nil, problems.Err()
	}
	if err := tomlfile.CheckFormat(file, data, Format); err != nil {
		return nil, err
	}
	var f overlayFile
	lines, err := tomlfile.Decode(file, data, &f)
	if err != nil {
		return nil, err
	}
	f.check(lines, p, &problems)
	if f.Process != p.Name {
		return nil, problems.Err() // nothing in it would fit
	}

	o := &Overlay{Name: f.Name, Params: f.Params, file: file}
	ids := p.ids()
	for _, name := range f.Files {
		if !isFile(name) {
			continue // reported by check
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			problems.Add(lines.Pos("files"), "%s: %s", name, reason(err))
			continue
		}
		// Each file is read on its own, so nothing goes on in the next one.
		text := scan(path.Join(dir, name), data, &problems)
		for _, l := range text {
			l.Added = true
		}
		root := parse(text, ids, true, &problems)
		o.Parts = append(o.Parts, parts(root, &problems)...)
	}
	sections := p.ids()
	for _, part := range o.Parts {
		if _, ok := sections[part.ID]; part.Kind == Addition && part.ID != "" && !ok {
			problems.Add(part.Pos, "add: the process %s %s has no section %s; it has %s", p.Name, p.Version, part.ID, syntax.List(sections))
		}
		p.check(part, ids, v, &problems)
	}
	if problems.Err() == nil { // a second complaint about the same defect would only confuse
		for _, part := range o.Parts {
			part.checkAlone(&problems)
		}
	}
	if err := problems.Err(); err != nil {
		return nil, err
	}
	return o, nil
}

// parts returns the additions and sections of a file, and reports what else there is.
func parts(root *Node, problems *diag.List) []*Node {
	var found []*Node
	reported := false // for text of several lines, only the first one
	for _, n := range root.Children {
		switch {
		case n.Kind == Addition || n.Kind == Section:
			found = append(found, n)
			reported = false
		case n.Kind == Text && n.Line.Blank() || reported:
		default:
			problems.Add(n.Pos, "this is outside of the parts of the overlay. A file can only have add blocks and sections, each section with exactly one heading of level 2, and blank lines between them")
			reported = true
		}
	}
	return found
}

func (f *overlayFile) check(lines tomlfile.Lines, p *Process, problems *diag.List) {
	bad := func(key []string, format string, args ...any) {
		problems.Add(lines.Pos(key...), "%s %s", tomlfile.Key(key...), fmt.Sprintf(format, args...))
	}
	if !syntax.IsWord(f.Name) {
		bad([]string{"name"}, "must be a lower-case word; digits, - and _ may follow the first letter")
	}
	if f.Process == "" {
		bad([]string{"process"}, "is missing")
	} else if f.Process != p.Name {
		bad([]string{"process"}, "is %q, but the process is %s", f.Process, p.Name)
		return
	}
	if len(f.Files) == 0 && len(f.Params) == 0 {
		bad([]string{"files"}, "must list at least one file, because there are no params either")
	}
	checkFiles(f.Files, bad)
	for _, name := range slices.Sorted(maps.Keys(f.Params)) {
		key := []string{"params", name}
		value := f.Params[name]
		param, ok := p.Params[name]
		switch {
		case !ok:
			bad(key, "is not a parameter of the process %s", p.Name)
		case param.Tightens == "":
			bad(key, "cannot be changed, because %s does not say in which direction it tightens", ManifestName)
		case !isWhole(param.Value):
			bad(key, "cannot be changed, because its value in %s is no whole number", ManifestName)
		case !isWhole(value):
			bad(key, "must be a whole number, written with digits only")
		case !stricter(value, param):
			bad(key, "is %s, which is not stricter than the %s of the process; it can only go %s", value, param.Value, param.Tightens)
		}
	}
}

var isWhole = regexp.MustCompile(`^(0|[1-9][0-9]*)$`).MatchString

// stricter compares two whole numbers of any size.
func stricter(value string, than Param) bool {
	c := len(value) - len(than.Value) // without leading zeros, the longer one is larger
	if c == 0 {
		c = strings.Compare(value, than.Value)
	}
	return than.Tightens == "up" && c > 0 || than.Tightens == "down" && c < 0
}

// With returns the process with overlays, which were loaded for it. Their order has no meaning.
func (p *Process) With(overlays []*Overlay) (*Process, error) {
	if len(overlays) == 0 {
		return p, nil
	}
	overlays = slices.Clone(overlays)
	slices.SortStableFunc(overlays, func(a, b *Overlay) int { return strings.Compare(a.Name, b.Name) })

	var problems diag.List
	with := *p
	with.Params = maps.Clone(p.Params)
	with.Additions = map[string][]*Node{}
	with.Sections = nil
	ids := map[string]diag.Pos{}
	for i, o := range overlays {
		if i > 0 && overlays[i-1].Name == o.Name {
			problems.Add(diag.Pos{File: o.file}, "the overlay in %s has the same name, %s", overlays[i-1].file, o.Name)
		}
		for name, value := range o.Params {
			if param := with.Params[name]; stricter(value, param) {
				param.Value, param.Overlay = value, o.file
				with.Params[name] = param
			}
		}
		for _, part := range o.Parts {
			if part.Kind == Addition {
				with.Additions[part.ID] = append(with.Additions[part.ID], part)
				continue
			}
			if first, ok := ids[part.ID]; ok {
				problems.Add(part.Pos, "section: the id %s is already used at %s", part.ID, first)
			}
			ids[part.ID] = part.Pos
			with.Sections = append(with.Sections, part)
		}
	}
	return &with, problems.Err()
}
