package target

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

const (
	cursorDir  = ".cursor/rules"
	cursorFile = ".cursorrules"
)

// instructionPaths are the files and directories in which a repository tells coding agents what to do.
var instructionPaths = []string{
	claudeFile, ".claude/CLAUDE.md", ".claude/rules", agentsFile, cursorDir, cursorFile, "GEMINI.md", ".github/copilot-instructions.md",
}

// Instructions is one of these files, or a directory with some.
type Instructions struct {
	Path  string
	Dir   bool
	Files int
	Bytes int64
}

// FindInstructions returns the instructions that the repository in root has. A link that leads out of it
// is an error.
func FindInstructions(root string) ([]Instructions, error) {
	inside, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer inside.Close()
	var all []Instructions
	for _, path := range instructionPaths {
		found := Instructions{Path: path}
		err := fs.WalkDir(inside.FS(), path, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if name == path {
				found.Dir = d.IsDir()
			}
			if !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			found.Files++
			found.Bytes += info.Size()
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s cannot be read; if it is a symbolic link, remove it: %w", path, err)
		}
		if found.Files > 0 {
			all = append(all, found)
		}
	}
	return all, nil
}

// Choose returns the targets that fit the instructions in root: a harness reads the process where it
// already looks, and reads it once.
func Choose(root string, found []Instructions) ([]string, error) {
	has := func(path string) bool {
		return slices.ContainsFunc(found, func(i Instructions) bool { return i.Path == path })
	}
	var names []string
	if has(agentsFile) {
		names = append(names, AgentsMD)
	}
	if has(claudeFile) {
		same := false
		if has(agentsFile) {
			var err error
			if same, err = sameText(root); err != nil {
				return nil, err
			}
		}
		if !same {
			names = append(names, ClaudeMD)
		}
	}
	if !has(agentsFile) && (has(cursorDir) || has(cursorFile)) {
		names = append(names, CursorRules)
	}
	return names, nil
}

// sameText reports whether CLAUDE.md and AGENTS.md are one file, or one imports the other.
func sameText(root string) (bool, error) {
	claude, err := os.Stat(filepath.Join(root, claudeFile))
	if err != nil {
		return false, err
	}
	agents, err := os.Stat(filepath.Join(root, agentsFile))
	if err != nil || os.SameFile(claude, agents) {
		return err == nil, err
	}
	for file, other := range map[string]string{claudeFile: agentsFile, agentsFile: claudeFile} {
		if text, _, err := Read(root, file); err != nil || hasImport(text, other) {
			return err == nil, err
		}
	}
	return false, nil
}
