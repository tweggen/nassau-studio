package cli

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"go.nassau-records.de/bahamas/internal/compile"
	"go.nassau-records.de/bahamas/internal/project"
	"go.nassau-records.de/bahamas/internal/source"
	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/vocab"
)

// promptSource is the prompt for the division of old instructions. It is a process source, so that the
// binding of the repository says how to reach its tools.
//
//go:embed prompt
var promptSource embed.FS

// promptFor compiles the prompt for a repository that has a manifest and a lock.
func promptFor(j job) (string, []string, error) {
	r, err := openRepository(j.out, " with bahamas init")
	if err != nil {
		return "", nil, err
	}
	if r.lock == nil {
		return "", nil, fmt.Errorf("there is no %s yet; run bahamas upgrade", project.LockName)
	}
	if other := r.otherSource(); other != "" {
		return "", nil, errors.New(other)
	}
	found, err := target.FindInstructions(r.root)
	if err != nil {
		return "", nil, err
	}
	if len(found) == 0 {
		return "", nil, errors.New("there are no instruction files to divide")
	}
	tree, _, err := r.lockedTree(j)
	if err != nil {
		return "", nil, err
	}
	l, err := r.loadLocked(tree)
	if err != nil {
		return "", nil, err
	}

	files, err := fs.Sub(promptSource, "prompt")
	if err != nil {
		panic(err) // The directory is part of the binary.
	}
	p, err := source.Load(files, "prompt", vocab.Builtin())
	if err != nil {
		return "", nil, err
	}
	var old, compiled []string
	for _, f := range found {
		name := "`" + f.Path + "`"
		if f.Dir {
			name = "every file in " + name
		}
		old = append(old, name)
	}
	for _, name := range r.manifest.Targets {
		file := "`" + targetProcess(l.process, l.binding).Path(name) + "`"
		if name == target.AgentsMD {
			file = "the part of " + file + " between the lines `bahamas:process-begin` and `bahamas:process-end`"
		}
		compiled = append(compiled, file)
	}
	p.Params["files"] = source.Param{Value: strings.Join(old, ", ")}
	p.Params["process"] = source.Param{Value: compiled[0]}
	p.Params["compiled"] = source.Param{Value: strings.Join(compiled, ", ")}

	b := l.binding.For(r.manifest.Targets[0])
	var tags []string
	// A binding does not have to say anything about a capability that its own process does not use.
	if imports, err := b.Available("knowledge.import_document"); err == nil && imports {
		tags = []string{"knowledge"}
	}
	result, err := compile.Compile(p, b, tags)
	var warnings []string
	for _, w := range result.Warnings {
		warnings = append(warnings, w.Error())
	}
	return result.Text, warnings, err
}
