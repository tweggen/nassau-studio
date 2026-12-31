// Package target puts a compiled process into the files that coding agents read.
package target

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
	"go.nassau-records.de/bahamas/internal/syntax"
)

// The names of the targets.
const (
	ClaudeMD    = "claude-md"
	AgentsMD    = "agents-md"
	CursorRules = "cursor-rules"
)

// Names lists the targets in the order they are written.
var Names = []string{AgentsMD, ClaudeMD, CursorRules}

const (
	agentsFile = "AGENTS.md"
	claudeFile = "CLAUDE.md"

	// codexLimit is how much of all AGENTS.md files together Codex reads by default, in bytes.
	codexLimit = 32 * 1024
)

// Process is a compiled process and where it came from.
type Process struct {
	Name, Version, Title string
	Output               string // the file name for claude-md
	Binding              string
	Text                 string
}

// origin says in an output where it comes from. It does not name the version of bahamas, because
// that would change every output with every release.
func (p Process) origin() string {
	return fmt.Sprintf("process %s %s, binding %s", p.Name, p.Version, p.Binding)
}

// path returns the file of a target.
func (p Process) path(name string) string {
	switch name {
	case ClaudeMD:
		return p.Output
	case CursorRules:
		return ".cursor/rules/" + p.Name + ".mdc"
	}
	return agentsFile
}

// File is what one target needs on disk.
type File struct {
	Path string // relative to the root, with /
	Want string // the full content
	Text int    // the line of Want on which the compiled text starts
	Part string // if only a part of the file belongs to Bahamas, that part, without what surrounds it

	// Todo is what a person has to do because Bahamas does not edit text it does not own. If
	// Blocked is set, the file cannot be written before that, and Want is empty.
	Todo    string
	Blocked bool
}

// Plan says what the file of a target has to contain. read returns the content of a file relative to
// the root, or false if there is none. If outputsOnly is set, the root is not that of a repository, so
// nothing has to import the output.
func Plan(name string, p Process, outputsOnly bool, read func(string) (string, bool, error)) (File, error) {
	switch name {
	case ClaudeMD:
		f := whole(name, p, fmt.Sprintf("%s%s. Do not edit; change the source and run bahamas sync. -->\n\n", compiledMark, p.origin()))
		if outputsOnly {
			return f, nil
		}
		text, found, err := read(claudeFile)
		if err != nil {
			return File{}, err
		}
		if !found {
			f.Todo = fmt.Sprintf("create %s with this line, or Claude Code will not load %s:\n\n@%s", claudeFile, p.Output, p.Output)
		} else if !hasImport(text, p.Output) {
			f.Todo = fmt.Sprintf("add this line to %s, between blank lines and outside of code and comments, or Claude Code will not load %s:\n\n@%s", claudeFile, p.Output, p.Output)
		}
		return f, nil

	case CursorRules:
		return whole(name, p, fmt.Sprintf("---\ndescription: %s\nalwaysApply: true\n---\n\n%s%s. Do not edit; change the source and run bahamas sync. -->\n\n", syntax.Quote(p.Title), compiledMark, p.origin())), nil

	case AgentsMD:
		return planAgents(p, read)
	}
	return File{}, fmt.Errorf("unknown target %s", name)
}

// whole is a file that belongs to Bahamas from its first line, which head starts.
func whole(name string, p Process, head string) File {
	return File{Path: p.path(name), Want: head + p.Text, Text: 1 + strings.Count(head, "\n")}
}

const (
	compiledMark = "<!-- Compiled by bahamas: " // starts a line in a file that Bahamas owns as a whole

	beginMark = "<!-- bahamas:process-begin"
	endMark   = "<!-- bahamas:process-end -->"
	mark      = "\ufeff" // the byte order mark some editors write
)

func planAgents(p Process, read func(string) (string, bool, error)) (File, error) {
	for _, line := range strings.Split(p.Text, "\n") {
		if isBegin(line) || isEnd(line) {
			return File{}, fmt.Errorf("the compiled text has the line %q, which would end the marked part of %s", strings.TrimSpace(line), agentsFile)
		}
	}
	head := fmt.Sprintf("%s %s. Do not edit up to process-end; change the source and run bahamas sync. -->\n\n", beginMark, p.origin())
	part := head + p.Text + "\n" + endMark + "\n"
	first := 1 + strings.Count(head, "\n") // of the text in part

	own := strings.TrimSuffix(part, "\n")
	text, found, err := read(agentsFile)
	if err != nil {
		return File{}, err
	}
	if !found {
		return File{Path: agentsFile, Want: part, Text: first, Part: own}, nil
	}
	lines := strings.SplitAfter(text, "\n")
	begin, end, markers := findPart(lines)
	if begin < 0 {
		what := "has no markers for the process"
		if markers > 0 {
			what = "does not have exactly one pair of markers for the process, each on its own line"
		}
		return File{Path: agentsFile, Part: own, Blocked: true, Todo: fmt.Sprintf(
			"%s %s. Put these two lines where the process should stand, remove any other markers, and run bahamas sync again:\n\n%s -->\n%s",
			agentsFile, what, beginMark, endMark)}, nil
	}
	if !strings.HasSuffix(lines[end], "\n") {
		part = strings.TrimSuffix(part, "\n")
	}
	// The text around the markers is not ours, so it stays as it is, byte for byte.
	if strings.HasSuffix(lines[begin], "\r\n") {
		part = strings.ReplaceAll(part, "\n", "\r\n")
	}
	if strings.HasPrefix(lines[begin], mark) {
		part = mark + part
	}
	return File{Path: agentsFile, Text: begin + first, Part: own, Want: strings.Join(lines[:begin], "") + part + strings.Join(lines[end+1:], "")}, nil
}

// findPart returns the lines with the two markers, or -1 if there is not exactly one pair, and how many
// markers there are.
func findPart(lines []string) (begin, end, markers int) {
	begin, end = -1, -1
	for i, line := range lines {
		switch {
		case isBegin(line):
			begin, markers = i, markers+1
		case isEnd(line):
			end, markers = i, markers+1
		}
	}
	if markers != 2 || begin < 0 || end < begin {
		return -1, -1, markers
	}
	return begin, end, markers
}

func isBegin(line string) bool {
	line = strings.TrimSpace(strings.TrimPrefix(line, mark))
	rest, ok := strings.CutPrefix(line, beginMark)
	return ok && strings.HasPrefix(rest, " ") && strings.Index(rest, "-->") == len(rest)-len("-->")
}

func isEnd(line string) bool {
	return strings.TrimSpace(line) == endMark
}

// Leftovers returns the files with something compiled that no chosen target needs any more, each with
// what a person has to do. names are the chosen targets. It looks where the other targets write, and
// at the paths in earlier, which may have had other names.
func Leftovers(p Process, names, earlier []string, read func(string) (string, bool, error)) ([]File, error) {
	places := map[string]bool{}
	for _, path := range earlier {
		places[path] = true
	}
	for _, name := range Names {
		places[p.path(name)] = true
	}
	for _, name := range names {
		for path := range places {
			// Where upper and lower case are the same, this is the file that is needed.
			if strings.EqualFold(path, p.path(name)) {
				delete(places, path)
			}
		}
	}
	var files []File
	for _, path := range slices.Sorted(maps.Keys(places)) {
		text, _, err := read(path)
		if errors.As(err, new(notOurs)) {
			continue // Bahamas has not written there, and no chosen target needs it
		} else if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, compiledMark) {
				files = append(files, File{Path: path, Blocked: true, Todo: fmt.Sprintf(
					"delete %s and anything that refers to it, such as an import. It was compiled for a target or under a name that is not used any more.", path)})
				break
			}
			// Markers that a person has put there for a first run do not name a process yet.
			if isBegin(line) && strings.Contains(line, beginMark+" process ") {
				files = append(files, File{Path: path, Blocked: true, Todo: fmt.Sprintf(
					"remove the part of %s from process-begin to process-end, with both lines. No target needs it any more.", path)})
				break
			}
		}
	}
	return files, nil
}

// Owned returns what Bahamas owns of the file, in the form that a digest is taken of: with LF.
func (f File) Owned() string {
	if f.Part != "" {
		return f.Part
	}
	return f.Want
}

// OwnedIn returns what Bahamas owns of the content on disk, in the same form as Owned.
func (f File) OwnedIn(disk string) string {
	disk = normalize(disk)
	if f.Part == "" {
		return disk
	}
	lines := strings.SplitAfter(disk, "\n")
	begin, end, _ := findPart(lines)
	if begin < 0 {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(strings.Join(lines[begin:end+1], ""), mark), "\n")
}

// normalize makes all line ends LF. A checkout on Windows can have CRLF, which is no difference.
func normalize(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// Warnings says what is unwise about the files as a whole.
func Warnings(names []string, files []File, outputsOnly bool) []string {
	var warnings []string
	has := map[string]bool{}
	for _, name := range names {
		has[name] = true
	}
	if has[AgentsMD] && has[CursorRules] && !outputsOnly {
		warnings = append(warnings, "the targets agents-md and cursor-rules together show the process twice to Cursor, which reads both")
	}
	for _, f := range files {
		if f.Path == agentsFile && len(f.Want) > codexLimit {
			warnings = append(warnings, fmt.Sprintf("%s has %d bytes, but Codex reads only %d by default and cuts off the rest", agentsFile, len(f.Want), codexLimit))
		}
	}
	return warnings
}

// Current reports whether the content on disk is the wanted one.
func (f File) Current(disk string) bool { return normalize(disk) == normalize(f.Want) }

// Diff shows the first differences between the content on disk and the wanted one.
func (f File) Diff(disk string) string {
	return diag.Diff(f.Path+" (on disk)", f.Path+" (compiled)", normalize(disk), normalize(f.Want))
}
