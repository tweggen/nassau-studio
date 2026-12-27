// Package target puts a compiled process into the files that coding agents read.
package target

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"go.nassau-records.de/bahamas/internal/diag"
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

// File is what one target needs on disk.
type File struct {
	Path string // relative to the root, with /
	Want string // the full content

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
		f := File{
			Path: p.Output,
			Want: fmt.Sprintf("<!-- Compiled by bahamas: %s. Do not edit; change the source and run bahamas sync. -->\n\n%s", p.origin(), p.Text),
		}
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
		title, err := yamlString(p.Title)
		if err != nil {
			return File{}, err
		}
		return File{
			Path: ".cursor/rules/" + p.Name + ".mdc",
			Want: fmt.Sprintf("---\ndescription: %s\nalwaysApply: true\n---\n\n<!-- Compiled by bahamas: %s. Do not edit; change the source and run bahamas sync. -->\n\n%s", title, p.origin(), p.Text),
		}, nil

	case AgentsMD:
		return planAgents(p, read)
	}
	return File{}, fmt.Errorf("unknown target %s", name)
}

// yamlString quotes a text. A JSON string is also a YAML string.
func yamlString(s string) (string, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(s)
	return strings.TrimSpace(b.String()), err
}

const (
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
	part := fmt.Sprintf("%s %s. Do not edit up to process-end; change the source and run bahamas sync. -->\n\n%s\n%s\n",
		beginMark, p.origin(), p.Text, endMark)

	text, found, err := read(agentsFile)
	if err != nil {
		return File{}, err
	}
	if !found {
		return File{Path: agentsFile, Want: part}, nil
	}
	lines := strings.SplitAfter(text, "\n")
	begin, end, pairs := -1, -1, 0
	for i, line := range lines {
		switch {
		case isBegin(line):
			begin, pairs = i, pairs+1
		case isEnd(line):
			end, pairs = i, pairs+1
		}
	}
	if pairs != 2 || begin < 0 || end < begin {
		what := "has no markers for the process"
		if pairs > 0 {
			what = "does not have exactly one pair of markers for the process, each on its own line"
		}
		return File{Path: agentsFile, Blocked: true, Todo: fmt.Sprintf(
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
	return File{Path: agentsFile, Want: strings.Join(lines[:begin], "") + part + strings.Join(lines[end+1:], "")}, nil
}

func isBegin(line string) bool {
	line = strings.TrimSpace(strings.TrimPrefix(line, mark))
	rest, ok := strings.CutPrefix(line, beginMark)
	return ok && strings.HasPrefix(rest, " ") && strings.Index(rest, "-->") == len(rest)-len("-->")
}

func isEnd(line string) bool {
	return strings.TrimSpace(line) == endMark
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
