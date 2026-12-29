// Package wiring reads packages. A package has the hooks and skills of an adapter for one harness.
// They are programs, so a person signs them; this package only reads them and executes nothing.
package wiring

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	// Format is the version of the package format that this package reads.
	Format = 0

	// FileName is the file that makes a directory beside adapter.toml a package.
	FileName = "wiring.toml"

	// SignatureName is the file with the signature of a package.
	SignatureName = "package.sig"
)

// Harnesses are the harnesses that a package can be for. Its directory has the name of one.
var Harnesses = []string{"claude-code"}

// The directories of a package.
const (
	hooksDir  = "hooks"
	skillsDir = "skills"
	skillFile = "SKILL.md"
)

var events = []string{"SessionStart", "UserPromptSubmit", "PreToolUse"}

// What has to be checked in, in lower case, so that no line of .gitignore may name it: the files of Bahamas
// and what the wiring is written to.
var checkedIn = []string{
	".bahamas.toml", ".bahamas.lock", ".gitignore", ".gitattributes",
	".claude/settings.json", ".claude/hooks", ".claude/skills",
}

// The longest time in seconds that a hook may make the user wait.
const maxTimeout = 60

// Package is a package whose wiring.toml has passed all checks.
type Package struct {
	Harness   string
	Name      string // that of the adapter
	Version   string
	Files     []string // sorted; without wiring.toml and package.sig
	Generates []string
	Machine   string // empty if nothing is needed
	Hooks     []Hook // in the order of the file

	// Contents has the bytes of wiring.toml and of each of Files by their path.
	Contents map[string][]byte

	// Signature is what package.sig contains. Nobody has verified it. It is nil if there is none.
	Signature []byte
}

// Hook is a program that the harness runs at an event.
type Hook struct {
	Event   string
	Matcher string // empty if there is none
	Run     string // one of the files of the package
	Timeout int    // in seconds
}

// Skills returns the names of the skills in the package.
func (p *Package) Skills() []string {
	var names []string
	for _, name := range p.Files {
		if parts := strings.Split(name, "/"); parts[0] == skillsDir && len(parts) >= 3 && !slices.Contains(names, parts[1]) {
			names = append(names, parts[1])
		}
	}
	return names
}

// Text returns the text that is signed. It covers exactly what Contents has.
func (p *Package) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "bahamas-package %d\n%s %s %s\n", Format, p.Name, p.Version, p.Harness)
	for _, name := range slices.Sorted(maps.Keys(p.Contents)) {
		fmt.Fprintf(&b, "%x  %s\n", sha256.Sum256(p.Contents[name]), name)
	}
	return b.String()
}
