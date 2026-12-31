package compile

import (
	"regexp"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/source"
)

// checkParts tests each part of an overlay as it is in the output. Loading has tested it as it is written,
// but what is dropped or substituted can bring other lines together.
func checkParts(out []outLine) error {
	var problems diag.List
	for start := 0; start < len(out); {
		end := start
		var texts []string
		for ; end < len(out) && out[end].part == out[start].part; end++ {
			texts = append(texts, out[end].text)
		}
		if part := out[start].part; part != nil {
			lines := out[start:end]
			source.StandsAlone(texts, part.Kind == source.Section, func(i int, defect string) {
				problems.Add(lines[i].pos, "as compiled, %q: %s", lines[i].text, defect)
			})
		}
		start = end
	}
	return problems.Err()
}

// goesOn matches a line that is something else if the line directly above it is another one: a row of a
// table, or the line that makes a heading.
var goesOn = regexp.MustCompile(`^(\||=+[ \t]*$|-+[ \t]*$)`)

// checkUnchanged compares the output with want, the one without the text of overlays: each line of want
// has to be there, unchanged and in the same order. It knows nothing about how the text was added, so it
// also finds a mistake there. Blank lines beside an added line count as added.
func checkUnchanged(want, out []outLine) error {
	var problems diag.List
	changed := func(l outLine, format string, args ...any) error {
		problems.Add(l.pos, "the overlays change the process, which they cannot. Without them, this line is %q; with them, "+format, append([]any{l.text}, args...)...)
		return problems.Err()
	}
	gap := false // something was added before the next line
	skip := func() (blanks int) {
		for gap && len(want) > 0 && want[0].text == "" {
			want = want[1:]
			blanks++
		}
		return blanks
	}
	for i, l := range out {
		if l.added {
			gap = true
			continue
		}
		if l.text == "" && (i > 0 && out[i-1].added || i+1 < len(out) && out[i+1].added) {
			continue
		}
		blanks := skip()
		if len(want) == 0 {
			problems.Add(l.pos, "the overlays change the process, which they cannot. With them, it has one more line, %q", l.text)
			return problems.Err()
		}
		next := want[0]
		if next.text != l.text {
			return changed(next, "%q stands in its place", l.text)
		}
		if gap && (next.text[:min(1, len(next.text))] == " " || blanks == 0 && goesOn.MatchString(next.text)) {
			return changed(next, "it is torn from the list item, the table or the heading that it belongs to, because the section before it ends there. Nothing can be added to that section")
		}
		want, gap = want[1:], false
	}
	skip()
	if len(want) > 0 {
		return changed(want[0], "it is missing")
	}
	return nil
}
