package cli

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.nassau-records.de/bahamas/internal/binding"
	"go.nassau-records.de/bahamas/internal/compile"
	"go.nassau-records.de/bahamas/internal/project"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/syntax"
)

func runExplain(args []string, stdout, stderr io.Writer) int {
	return runJob("explain", args, stdout, stderr, "stopped", func(j job) (result, error) {
		file, n := "", 0
		if j.line != "" {
			var err error
			if file, n, err = parseLine(j.line); err != nil {
				return result{}, err
			}
		}
		e, err := openExplanation(j)
		if err != nil {
			return result{}, err
		}
		if j.line == "" {
			report, err := e.missing()
			return result{report: report}, err
		}
		report, err := e.line(file, n)
		return result{report: report}, err
	})
}

// parseLine reads a place such as AGENTS.md:12. The file is relative to the root of the repository, as in all
// messages.
func parseLine(s string) (file string, line int, err error) {
	at := strings.LastIndex(s, ":")
	if at > 0 {
		line, err = strconv.Atoi(s[at+1:])
	}
	if at <= 0 || err != nil || line < 1 {
		return "", 0, fmt.Errorf("%q is not the line of a file; write it as FILE:LINE, such as AGENTS.md:12", s)
	}
	return path.Clean(filepath.ToSlash(s[:at])), line, nil
}

// explanation is what a repository compiles to, with the origin of every line.
type explanation struct {
	*repository
	*loaded
	outputs []output
}

func openExplanation(j job) (*explanation, error) {
	r, l, err := openSource(j, "")
	if err != nil {
		return nil, err
	}
	tags, err := l.process.ProfileTags(r.manifest.Profile, r.manifest.Tags)
	if err != nil {
		return nil, err
	}
	// Without the warnings, which sync and check give.
	outputs, _, err := compileFor(l.process, l.binding, r.manifest.Targets, tags, r.root, false)
	return &explanation{r, l, outputs}, err
}

// current makes sure that the lines of a file are those of the compiled text.
func current(o output) error {
	switch {
	case o.same:
		return nil
	case !o.found:
		return fmt.Errorf("%s does not exist; run bahamas sync", o.Path)
	}
	return fmt.Errorf("%s is not what the commit in %s compiles to, so its lines are not those of the source. bahamas check shows the difference", o.Path, project.LockName)
}

// from names the version of the process.
func (e *explanation) from() string {
	return fmt.Sprintf("%s %s, commit %.12s", e.process.Name, e.process.Version, e.repository.lock.Commit)
}

// line explains a line of a compiled file.
func (e *explanation) line(file string, n int) (string, error) {
	var paths []string
	for _, o := range e.outputs {
		paths = append(paths, o.Path)
	}
	at := slices.Index(paths, file)
	if at < 0 {
		return "", fmt.Errorf("%s is not a file that is compiled here; there are %s", file, strings.Join(paths, ", "))
	}
	o := e.outputs[at]
	if err := current(o); err != nil {
		return "", err
	}
	place := fmt.Sprintf("%s:%d", file, n)
	i, count := n-o.Text, len(o.origin.Lines)
	switch {
	case o.Part != "" && (i < -1 || i > count): // between the markers, a blank line is on each side of the text
		return "", fmt.Errorf("%s is not between the markers, so it does not come from the process", place)
	case o.Part == "" && i >= count:
		return "", fmt.Errorf("%s has only %d lines", file, o.Text+count-1)
	case i < 0 || i == count:
		return place + " is not from the source. Bahamas puts it around the text of the process.\n", nil
	}
	l := o.origin.Lines[i]
	if l.Source == nil {
		return place + " is a blank line. Bahamas makes one of several, and puts one around what an overlay adds.\n", nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s is in %s\n", place, section(l))
	list := func(name string, items []string) {
		if len(items) == 0 {
			items = []string{"-"}
		}
		for _, item := range items {
			fmt.Fprintf(&b, "  %-8s %s\n", name, strings.ReplaceAll(item, "\n", "\n             "))
			name = ""
		}
	}
	text := l.Source.Pos.String()
	if l.Part != nil {
		text += ", an overlay"
	}
	list("text", []string{text + ", " + e.from()})
	list("only if", add(nil, l.OnlyIf...))
	var uses, dropped []string
	for _, use := range l.Uses {
		uses = add(uses, e.uses(e.manifest.Targets[at], use)...)
		dropped = add(dropped, e.dropped(use)...)
	}
	list("uses", uses)
	list("dropped", dropped)
	return b.String(), nil
}

// add appends what is not there yet. A line can have the same placeholder twice.
func add(to []string, items ...string) []string {
	for _, s := range items {
		if !slices.Contains(to, s) {
			to = append(to, s)
		}
	}
	return to
}

func section(l compile.Line) string {
	if l.Section == "" {
		return "no numbered section"
	}
	return fmt.Sprintf("§%d, %s", l.Number, l.Section)
}

// uses says what has replaced a placeholder. A note that nobody supplies is only in dropped.
func (e *explanation) uses(target string, use compile.Use) []string {
	name := "{{" + use.Name + "}}: "
	file := e.manifest.Source.Binding
	toml := path.Join(e.manifest.Source.Process, source.ManifestName)
	switch use.Kind {
	case syntax.SectionRef:
		return []string{name + "the number of the section " + use.Target}
	case syntax.Param:
		if overlay := e.process.Params[use.Target].Overlay; overlay != "" {
			toml = overlay
		}
		return []string{name + "params of " + toml}
	case syntax.Role:
		if use.Bound {
			return []string{fmt.Sprintf("%stargets.%s.roles of %s", name, target, file)}
		}
		return []string{name + "roles of " + toml}
	case syntax.Note:
		if !use.Bound {
			return nil
		}
	}
	steps := e.binding.Steps(use.Placeholder)
	if len(steps) == 0 {
		return []string{fmt.Sprintf("%sits else text, because %s has no row for %s", name, file, use.Target)}
	}
	if !use.Bound {
		return []string{fmt.Sprintf("%sits else text, because row %s of %s says unavailable", name, steps[0].Row, file)}
	}
	var b strings.Builder
	for i, s := range steps {
		if i > 0 {
			fmt.Fprintf(&b, "\nand in it %s: ", s.About)
		}
		e.step(&b, s)
	}
	return []string{name + b.String()}
}

// step says which adapter has answered, and where the parameters in its text come from.
func (e *explanation) step(b *strings.Builder, s binding.Step) {
	file := e.manifest.Source.Binding
	row := "row " + s.Row + " of " + file
	if s.Row == "" {
		row = "no row in " + file + ", so the default"
	}
	if s.Adapter == nil {
		fmt.Fprintf(b, "%s says unavailable", row)
		return
	}
	fmt.Fprintf(b, "%s, adapter %s %s", row, s.Adapter.Name, s.Adapter.Version)
	for _, p := range s.Params {
		from := "default of the adapter"
		switch p.From {
		case binding.FromBinding:
			from = "params." + s.Alias + " of " + file
		case binding.FromOverride:
			from = "params." + s.Alias + " of " + project.ManifestName
		}
		fmt.Fprintf(b, "\n  %s: %s", p.Name, from)
	}
}

// dropped names the arguments that a tool cannot take, and a note that nobody supplies.
func (e *explanation) dropped(use compile.Use) []string {
	switch {
	case use.Kind == syntax.Note && !use.Bound:
		text := "note {{" + use.Name + "}}: nobody supplies it"
		if use.Else != nil && *use.Else != "" {
			text += ", so its else text stands there"
		}
		return []string{text}
	case !use.Bound:
		return nil
	}
	var all []string
	for _, s := range e.binding.Steps(use.Placeholder) {
		for _, name := range s.Drops {
			all = append(all, fmt.Sprintf("argument %s of %s: the adapter %s %s does not support it", name, s.About, s.Adapter.Name, s.Adapter.Version))
		}
	}
	return all
}

// missing lists what is not in the files, and what overlays have added.
func (e *explanation) missing() (string, error) {
	// Most of it is the same for all targets, and then it is only there once.
	var leftOut, dropped, added []string
	for _, name := range slices.Sorted(maps.Keys(e.process.Params)) {
		if p := e.process.Params[name]; p.Overlay != "" {
			added = add(added, fmt.Sprintf("%s: the parameter %s is %s", p.Overlay, name, p.Value))
		}
	}
	for _, o := range e.outputs {
		if err := current(o); err != nil {
			return "", err
		}
		slices.SortStableFunc(o.origin.LeftOut, func(a, b compile.LeftOut) int {
			x, y := a.Lines[0].Pos, b.Lines[0].Pos
			return cmp.Or(cmp.Compare(x.File, y.File), cmp.Compare(x.Line, y.Line))
		})
		for _, l := range o.origin.LeftOut {
			leftOut = add(leftOut, fmt.Sprintf("%s: %s\n    %s", span(l.Lines[0], l.Lines[len(l.Lines)-1]), l.Reason, strings.TrimSpace(l.Lines[0].Raw())))
		}
		lines := o.origin.Lines
		for i, l := range lines {
			for _, use := range l.Uses {
				for _, text := range e.dropped(use) {
					dropped = add(dropped, l.Source.Pos.String()+": "+text)
				}
			}
			if l.Part == nil || i > 0 && lines[i-1].Part == l.Part {
				continue
			}
			end := i // the last line of this part; neither it nor the first one is blank
			for end+1 < len(lines) && lines[end+1].Part == l.Part {
				end++
			}
			added = add(added, fmt.Sprintf("%s: %s:%s, in %s", span(l.Source, lines[end].Source), o.Path, numbers(o.Text+i, o.Text+end), section(l)))
		}
	}

	var b strings.Builder
	list := func(title string, items []string) {
		if len(items) == 0 {
			items = []string{"nothing"}
		}
		fmt.Fprintf(&b, "\n%s:\n  %s\n", title, strings.Join(items, "\n  "))
	}
	fmt.Fprintf(&b, "%s, with %s\n", e.from(), e.manifest.Source.Binding)
	list("Left out", leftOut)
	list("Dropped from lines that are there", dropped)
	list("Added by overlays", added)
	return b.String(), nil
}

// span is the place of the text from one line of a source to another. A part can go on in the next file.
func span(first, last *source.Line) string {
	if first.Pos.File != last.Pos.File {
		return first.Pos.String() + " to " + last.Pos.String()
	}
	return first.Pos.File + ":" + numbers(first.Pos.Line, last.Pos.Line)
}

func numbers(first, last int) string {
	if first == last {
		return strconv.Itoa(first)
	}
	return fmt.Sprintf("%d-%d", first, last)
}
