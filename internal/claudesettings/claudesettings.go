// Package claudesettings edits the entries of Bahamas in the settings of Claude Code. The file belongs to
// others too, so everything else in it stays as it is. All of this works on text; nothing is read from or
// written to a disk.
package claudesettings

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"go.nassau-records.de/bahamas/internal/syntax"
	"go.nassau-records.de/bahamas/internal/wiring"
)

// Path is where the settings are in a repository.
const Path = ".claude/settings.json"

// An entry whose command starts and ends like this belongs to Bahamas, whatever else is in it. That also
// finds one whose directory is gone.
const (
	commandStart = `bash "$CLAUDE_PROJECT_DIR"/.claude/hooks/`
	commandEnd   = " # bahamas"
)

// Entry is a hook that somebody else has put into the settings.
type Entry struct {
	Event   string
	Matcher string // empty if there is none
	Type    string
	Command string // empty if the type has none
}

// Result is what the settings contain and what they have to contain.
type Result struct {
	// Current reports whether the entries of Bahamas are the ones that the packages stand for. If it is
	// not set, Text has to be written.
	Current bool
	Text    string // the whole file; empty if there is none and none is needed

	DisableAllHooks bool    // then no hook runs, whatever the file says about it
	Others          []Entry // in the order of the file
}

// errOthers can only come from a mistake in this package.
var errOthers = errors.New("the change would affect more than the entries of bahamas, so it was not made; this is a defect in bahamas")

// Plan says what the settings have to contain for the hooks of the packages. text is the content of the
// file, and found is false if there is no file. The error is a diag.Problems value if the file cannot
// be used.
func Plan(text string, found bool, packages []*wiring.Package) (*Result, error) {
	return plan(text, found, packages, edit)
}

// plan does what Plan says with any edit, so that a test can show that a wrong one does no harm.
func plan(text string, found bool, packages []*wiring.Package, edit func(root *value, wanted []group)) (*Result, error) {
	wanted, err := expected(packages)
	if err != nil {
		return nil, err
	}
	if !found {
		if len(wanted) == 0 {
			return &Result{Current: true}, nil
		}
		text = "{}"
	}
	root, err := read(text)
	if err != nil {
		return nil, err
	}
	r := &Result{Current: found && current(root, wanted), Text: text, Others: others(root)}
	if v := root.get("disableAllHooks"); v != nil {
		r.DisableAllHooks = v.kind == 't'
	}
	if r.Current {
		return r, nil
	}

	before := rest(root)
	edit(root, wanted)
	var b strings.Builder
	root.write(&b, "")
	b.WriteString("\n")
	r.Text = b.String()
	after, err := read(r.Text)
	if err != nil || rest(after) != before || !current(after, wanted) {
		return nil, errOthers
	}
	return r, nil
}

// group is what Bahamas adds to the list of an event.
type group struct {
	event string
	value *value
}

// expected returns the groups for the hooks of the packages, in their order.
func expected(packages []*wiring.Package) ([]group, error) {
	packages = slices.SortedStableFunc(slices.Values(packages), func(a, b *wiring.Package) int { return strings.Compare(a.Name, b.Name) })
	var groups []group
	for _, p := range packages {
		// Without this check, a name could be a command of its own.
		if err := p.CheckPlaces(); err != nil {
			return nil, err
		}
		for _, h := range p.Hooks {
			entry := object(
				"type", quote("command"),
				"shell", quote("bash"),
				"timeout", &value{kind: '0', text: strconv.Itoa(h.Timeout)},
				"command", quote(commandStart+p.Name+"/"+strings.TrimPrefix(h.Run, "hooks/")+commandEnd),
			)
			g := object("hooks", &value{kind: '[', items: []*value{entry}})
			if h.Matcher != "" {
				g.members = slices.Insert(g.members, 0, object("matcher", quote(h.Matcher)).members...)
			}
			groups = append(groups, group{h.Event, g})
		}
	}
	return groups, nil
}

func quote(s string) *value { return &value{kind: '"', text: syntax.Quote(s)} }

// object makes an object from names and values in turn.
func object(pairs ...any) *value {
	v := &value{kind: '{'}
	for i := 0; i < len(pairs); i += 2 {
		name := pairs[i].(string)
		v.members = append(v.members, member{name, syntax.Quote(name), pairs[i+1].(*value)})
	}
	return v
}

// read parses the settings and checks the shape of what the other functions look at.
func read(text string) (*value, error) {
	root, err := parse(text)
	if err != nil {
		return nil, err
	}
	if root.kind != '{' {
		return nil, bad(root.line, "has to be an object")
	}
	hooks := root.get("hooks")
	if hooks == nil {
		return root, nil
	}
	if hooks.kind != '{' {
		return nil, bad(hooks.line, "hooks has to be an object")
	}
	for _, event := range hooks.members {
		if event.kind != '[' {
			return nil, bad(event.line, "hooks.%s has to be a list", event.name)
		}
		for _, g := range event.items {
			if g.kind != '{' {
				return nil, bad(g.line, "hooks.%s has to contain only objects", event.name)
			}
			entries := g.get("hooks")
			if entries == nil || entries.kind != '[' {
				return nil, bad(g.line, "an object in hooks.%s has to have a list with the name hooks", event.name)
			}
			for _, entry := range entries.items {
				if entry.kind != '{' {
					return nil, bad(entry.line, "the list hooks in hooks.%s has to contain only objects", event.name)
				}
			}
		}
	}
	return root, nil
}

// events returns the lists of the events. The settings have passed read.
func events(root *value) []member {
	if hooks := root.get("hooks"); hooks != nil {
		return hooks.members
	}
	return nil
}

func isOurs(entry *value) bool {
	command := entry.get("command").str()
	return strings.HasPrefix(command, commandStart) && strings.HasSuffix(command, commandEnd)
}

// current reports whether the groups with entries of Bahamas are exactly the wanted ones, for each event in
// their order.
func current(root *value, wanted []group) bool {
	left := map[string][]*value{}
	for _, g := range wanted {
		left[g.event] = append(left[g.event], g.value)
	}
	for _, event := range events(root) {
		for _, g := range event.items {
			if !slices.ContainsFunc(g.get("hooks").items, isOurs) {
				continue
			}
			next := left[event.name]
			if len(next) == 0 || !g.equal(next[0]) {
				return false
			}
			left[event.name] = next[1:]
		}
	}
	for _, groups := range left {
		if len(groups) > 0 {
			return false
		}
	}
	return true
}

func others(root *value) []Entry {
	var list []Entry
	for _, event := range events(root) {
		for _, g := range event.items {
			for _, entry := range g.get("hooks").items {
				if !isOurs(entry) {
					list = append(list, Entry{event.name, g.get("matcher").str(), entry.get("type").str(), entry.get("command").str()})
				}
			}
		}
	}
	return list
}

// edit removes the entries of Bahamas with everything that is empty without them, and adds the wanted
// groups at the end of their lists.
func edit(root *value, wanted []group) {
	hooks := root.get("hooks")
	if hooks == nil {
		root.members = append(root.members, object("hooks", object()).members...)
		hooks = root.get("hooks")
	}
	changed := map[string]bool{}
	for _, event := range hooks.members {
		event.items = slices.DeleteFunc(event.items, func(g *value) bool {
			entries := g.get("hooks")
			had := len(entries.items)
			entries.items = slices.DeleteFunc(entries.items, isOurs)
			removed := len(entries.items) < had
			changed[event.name] = changed[event.name] || removed
			return removed && len(entries.items) == 0
		})
	}
	for _, g := range wanted {
		list := hooks.get(g.event)
		if list == nil {
			list = &value{kind: '['}
			hooks.members = append(hooks.members, object(g.event, list).members...)
		}
		list.items = append(list.items, g.value)
	}
	hooks.members = slices.DeleteFunc(hooks.members, func(event member) bool {
		return changed[event.name] && len(event.items) == 0
	})
	if len(hooks.members) == 0 {
		root.members = slices.DeleteFunc(root.members, func(m member) bool { return m.name == "hooks" })
	}
}

// rest returns the text of the settings without white space and without the entries of Bahamas. It is there
// to find a mistake in edit, so it shares only isOurs with it. A list or object for hooks that is empty does
// not count, because an entry of Bahamas may have been the only one in it.
func rest(root *value) string {
	var all strings.Builder
	for _, m := range root.members {
		if m.name != "hooks" {
			all.WriteString(m.text + ":" + compact(m.value) + ",")
			continue
		}
		var events strings.Builder
		for _, event := range m.members {
			var groups strings.Builder
			for _, g := range event.items {
				var group strings.Builder
				ours, more := false, false
				for _, part := range g.members {
					group.WriteString(part.text + ":")
					if part.name != "hooks" {
						group.WriteString(compact(part.value) + ",")
						continue
					}
					group.WriteString("[")
					for _, entry := range part.items {
						if isOurs(entry) {
							ours = true
						} else {
							more = true
							group.WriteString(compact(entry) + ",")
						}
					}
					group.WriteString("],")
				}
				if more || !ours {
					groups.WriteString("{" + group.String() + "},")
				}
			}
			if groups.Len() > 0 {
				events.WriteString(event.text + ":[" + groups.String() + "],")
			}
		}
		if events.Len() > 0 {
			all.WriteString(m.text + ":{" + events.String() + "},")
		}
	}
	return all.String()
}

// compact returns the text of a value without white space.
func compact(v *value) string {
	var b strings.Builder
	switch v.kind {
	case '{':
		b.WriteString("{")
		for _, m := range v.members {
			b.WriteString(m.text + ":" + compact(m.value) + ",")
		}
		b.WriteString("}")
	case '[':
		b.WriteString("[")
		for _, item := range v.items {
			b.WriteString(compact(item) + ",")
		}
		b.WriteString("]")
	default:
		b.WriteString(v.text)
	}
	return b.String()
}
