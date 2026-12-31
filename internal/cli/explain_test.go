package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const allTargets = `targets = ["agents-md", "claude-md", "cursor-rules"]`

var (
	sourceOf    = regexp.MustCompile(`(?m)^  text     (\S+):([0-9]+), `)
	leftOutAt   = regexp.MustCompile(`(?m)^  (\S+):([0-9]+)(?:-([0-9]+))?: `)
	directive   = regexp.MustCompile(`^ *<!-- bahamas:`)
	placeholder = regexp.MustCompile(` ?\{\{[^}]*\}\} ?`)
	numbered    = regexp.MustCompile(`^( *)1\\\. `)
)

// madeFrom reports whether a line of an output can come from a line of a source. It knows nothing of how
// Bahamas compiles, only what a line keeps: its text around the placeholders.
func madeFrom(line, raw string) bool {
	raw = strings.ReplaceAll(raw, `\{{`, "\x00")
	var b strings.Builder
	at := 0
	for _, m := range placeholder.FindAllStringIndex(raw, -1) {
		b.WriteString(regexp.QuoteMeta(raw[at:m[0]]) + ".*")
		at = m[1]
	}
	b.WriteString(regexp.QuoteMeta(raw[at:]))
	pattern := numbered.ReplaceAllString(b.String(), `$1[0-9]+\. `)
	if title, ok := strings.CutPrefix(pattern, "## "); ok {
		pattern = `## ([0-9]+\. )?` + title
	}
	return regexp.MustCompile("^ *" + strings.ReplaceAll(pattern, "\x00", `\{\{`) + "$").MatchString(line)
}

// Every line of every output of the example has the source that explain names, and the lines of the source
// that have no output are those that it says are left out.
func TestExplainExample(t *testing.T) {
	p := newSource(t, examples)
	edit(t, filepath.Join(p.source, "process/process.toml"), func(s string) string { return s + profiles })
	p.commit()
	edit(t, p.path("CLAUDE.md"), to("@"+lighthouse+"\n"))
	const marked = "# Ours\n\n<!-- bahamas:process-begin -->\n<!-- bahamas:process-end -->\n\nOurs again.\n"
	tests := []struct{ binding, settings, overlay string }{
		{"files", `profile = "library"`, ""},
		{"files", "profile = \"site\"\ntags = [\"translations\"]", security},
		{"bare", `profile = "site"`, ""},
		{"bare", "profile = \"library\"\ntags = [\"translations\"]", security},
	}
	for _, tt := range tests {
		t.Run(tt.binding+" "+tt.settings, func(t *testing.T) {
			edit(t, p.path("AGENTS.md"), to(marked))
			p.manifest(allTargets+"\n"+tt.settings, tt.overlay+"\n")
			p.replace(p.path(".bahamas.toml"), "bindings/files", "bindings/"+tt.binding)
			p.run(0, "upgrade")

			raw := map[string][]string{} // the lines of the source
			names := []string{"process/process.md", "process/releases.md"}
			if tt.overlay != "" {
				names = append(names, "overlays/security/security.md")
			}
			for _, name := range names {
				data, err := os.ReadFile(filepath.Join(p.source, name))
				if err != nil {
					t.Fatal(err)
				}
				raw[name] = strings.Split(string(data), "\n")
			}
			e, err := openExplanation(job{out: p.root, checkout: p.source})
			if err != nil {
				t.Fatal(err)
			}
			for _, o := range e.outputs {
				found := map[string]bool{}
				lines := strings.Split(strings.TrimSuffix(p.read(o.Path), "\n"), "\n")
				own := false // this is the text of the process
				for i, line := range lines {
					place := fmt.Sprintf("%s:%d", o.Path, i+1)
					if o.Path == "AGENTS.md" && (i < 3 || i >= len(lines)-3) {
						if _, err := e.line(o.Path, i+1); err == nil || !strings.Contains(err.Error(), "is not between the markers") {
							t.Errorf("%s: error is %v", place, err)
						}
						continue
					}
					text, err := e.line(o.Path, i+1)
					if err != nil {
						t.Fatal(err)
					}
					at := sourceOf.FindStringSubmatch(text)
					own = (own || line == "# How the Lighthouse team works") && (o.Path != "AGENTS.md" || i < len(lines)-4)
					switch {
					case !own:
						if !strings.HasPrefix(text, place+" is not from the source.") {
							t.Errorf("around the text of the process:\n%s", text)
						}
					case line == "" && at == nil:
						if !strings.HasPrefix(text, place+" is a blank line and has no source.") {
							t.Errorf("for a blank line:\n%s", text)
						}
					case at == nil:
						t.Errorf("no source for %q:\n%s", line, text)
					default:
						n, _ := strconv.Atoi(at[2])
						if n > len(raw[at[1]]) || !madeFrom(line, raw[at[1]][n-1]) {
							t.Errorf("%s is %q, which does not come from %s:%d", place, line, at[1], n)
						}
						if found[at[1]+":"+at[2]] {
							t.Errorf("%s:%d is named twice", at[1], n)
						}
						found[at[1]+":"+at[2]] = true
					}
				}

				_, report, _ := strings.Cut(e.missing(), "\nLeft out:\n")
				report, _, _ = strings.Cut(report, "\n\n")
				for _, m := range leftOutAt.FindAllStringSubmatch(report, -1) {
					first, _ := strconv.Atoi(m[2])
					last, err := strconv.Atoi(m[3])
					if err != nil {
						last = first
					}
					for n := first; n <= last; n++ {
						place := fmt.Sprintf("%s:%d", m[1], n)
						if found[place] {
							t.Errorf("%s is in %s and also left out", place, o.Path)
						}
						found[place] = true
					}
				}
				for name, lines := range raw {
					for i, line := range lines {
						if place := fmt.Sprintf("%s:%d", name, i+1); line != "" && !directive.MatchString(line) && !found[place] {
							t.Errorf("%s is neither in %s nor left out", place, o.Path)
						}
					}
				}
			}
		})
	}
}

// What explain says about the example besides the place in the source.
func TestExplain(t *testing.T) {
	p := newProject(t)
	p.manifest(allTargets+"\ntags = [\"website\"]", security+"\n\n[params.github]\nrepo = \"example/other\"\n")
	p.run(0, "upgrade")
	state := p.state()
	line := func(file, text string) string {
		t.Helper()
		before, _, ok := strings.Cut(p.read(file), text)
		if !ok {
			t.Fatalf("%s has no %q", file, text)
		}
		return fmt.Sprintf("%s:%d", file, strings.Count(before, "\n")+1)
	}
	says := func(text, want string) {
		t.Helper()
		text = commitID.ReplaceAllString(text, "commit X")
		if !strings.HasSuffix(text, want) {
			t.Errorf("got\n%s\nwant\n%s", text, want)
		}
	}

	says(p.run(0, "explain"), `lighthouse 1.3.0, commit X, with bindings/files.toml

Left out:
  overlays/security/security.md:4: unavailable: ci.status
    - Merge it only when the tests have passed ({{ref.checks}}): {{ci.status}}.
  process/process.md:12: nothing replaces {{tracker.claim.note.holder}}
    {{tracker.claim.note.holder}}
  process/process.md:17: unavailable: tracker.link
    1. connect the two: {{tracker.link relation=caused_by}};
  process/process.md:22: unavailable: tracker.release
    Then give the ticket back: {{tracker.release}}.
  process/process.md:46: unavailable: deployment.live_revision
    Compare the live site with the merge commit before you call it published.
  process/process.md:50-54: unavailable: ci.name, ci.status, ci.runs
    ## Checks
  process/process.md:64: nothing replaces {{knowledge.brief.note.delivery}}
    {{knowledge.brief.note.delivery else ""}}
  process/releases.md:21: tags not set: translations
    The website in all languages follows on the same day.
  process/releases.md:29-32: tags not set: translations
    ## Translations

Dropped from lines that are there:
  process/process.md:8: note {{tracker.note.fallback}}: nobody supplies it
  process/releases.md:36: argument text of knowledge.record_convention: the adapter bare 0.1.0 does not support it

Added by overlays:
  overlays/security/overlay.toml: the parameter review.max_days is 2
  overlays/security/security.md:2: in §2, changes
  overlays/security/security.md:8-13: in §5, security-reports
`)

	place := line("AGENTS.md", "  set `state: done`")
	says(p.run(0, "explain "+place), place+` is in §2, changes
  text     process/process.md:36, lighthouse 1.3.0, commit X
  only if  -
  uses     {{tracker.set_state}}: row tracker of bindings/files.toml, adapter files 0.1.0
               dir: default of the adapter
           {{tracker.set_state.note.merge_guard}}: row tracker of bindings/files.toml, adapter files 0.1.0
             and in it codehost.merge_state: row codehost of bindings/files.toml, adapter github 0.3.0
               repo: params.github of .bahamas.toml
  dropped  -
`)
	for _, tt := range []struct{ text, want string }{
		{"3. Make a separate", "\n  uses     {{workspace.create_worktree}}: no row in bindings/files.toml, so the default, adapter git "},
		{"  after 2 days", "\n  uses     {{param.review.max_days}}: params of overlays/security/overlay.toml\n           {{roles.owner}}: roles of process/process.toml\n"},
		{"- **A change to the handling", " is in §2, changes\n  text     overlays/security/security.md:2, an overlay, lighthouse "},
		{"- Before you change", "\n               file: params.notebook of bindings/files.toml\n"},
		{"- Read what is known", "{{knowledge.brief}}: its else text, because row knowledge.brief of bindings/files.toml says unavailable\n"},
		{"A change to the website", "\n  only if  tag website\n  uses     -\n"},
		{"Work is tracked", "\n  dropped  note {{tracker.note.fallback}}: nobody supplies it\n"},
		{"Anyone can propose", " is in no numbered section\n"},
		{"Every Thursday", "\n  uses     {{param.release.weekday}}: params of process/process.toml\n           {{roles.owner}}: roles of process/process.toml\n           {{ref.changes}}: the number of the section changes\n"},
	} {
		p.run(0, "explain "+line(lighthouse, tt.text), tt.want)
	}

	if out := p.run(0, "explain "+line(lighthouse, "Work is tracked")); strings.Contains(out, "else text") {
		t.Errorf("a note that nobody supplies has no else text:\n%s", out)
	}

	// The other binding has what this one lacks, and words of its own for a target.
	p.replace(p.path(".bahamas.toml"), "files.toml", "bare.toml")
	p.run(0, "upgrade")
	p.run(0, "explain "+line(lighthouse, "2. Claim"), "\n  dropped  argument branch of tracker.claim: the adapter github 0.3.0 does not support it\n")
	p.run(0, "explain "+line(lighthouse, "   2. connect"), "\n  only if  tracker.link\n")
	p.run(0, "explain "+line(lighthouse, "whether `main`"), "\n  only if  ci.name\n           ci.status\n           workspace.main_branch\n           ci.runs\n")
	p.run(0, "explain "+line(lighthouse, "- The change is"), "{{roles.reviewer}}: targets.claude-md.roles of bindings/bare.toml\n")
	p.run(0, "explain "+line("AGENTS.md", "- The change is"), "{{roles.reviewer}}: roles of process/process.toml\n")
	if state == p.state() {
		t.Error("the other binding changed nothing")
	}
}

func TestExplainStops(t *testing.T) {
	p := newProject(t)
	manifest := p.read(".bahamas.toml")
	if err := os.Remove(p.path(".bahamas.toml")); err != nil {
		t.Fatal(err)
	}
	if out := p.run(2, "explain", ".bahamas.toml does not exist; create it\n"); strings.Contains(out, "--process") {
		t.Errorf("explain has no form without a manifest:\n%s", out)
	}
	edit(t, p.path(".bahamas.toml"), to(manifest))
	p.run(2, "explain", "there is no .bahamas.lock yet; run bahamas upgrade")
	p.manifest(`targets = ["agents-md", "claude-md"]`, "")
	edit(t, p.path("AGENTS.md"), to("# Ours\n\n<!-- bahamas:process-begin -->\n<!-- bahamas:process-end -->\nOurs again."))
	p.run(0, "upgrade")
	last := strings.Count(p.read(lighthouse), "\n")

	state := p.state()
	if code, _, stderr := run("explain", "", "--out", p.root); code != 2 || !strings.Contains(stderr, "FILE:LINE is empty") {
		t.Errorf("an empty argument: %d, %s", code, stderr)
	}
	if code, _, stderr := run("explain", "a\nb:1", "--out", p.root); code != 2 || !strings.Contains(stderr, `"a\nb" is not a file`) {
		t.Errorf("a file with a line break in its name: %d, %s", code, stderr)
	}
	for command, want := range map[string]string{
		"explain " + lighthouse:                                `"LIGHTHOUSE-PROCESS.md" is not the line of a file; write it as FILE:LINE`,
		"explain " + lighthouse + ":x":                         "is not the line of a file",
		"explain " + lighthouse + ":0":                         "is not the line of a file",
		"explain :3":                                           "is not the line of a file",
		"explain CLAUDE.md:1":                                  `"CLAUDE.md" is not a file that is compiled here; there are AGENTS.md, ` + lighthouse,
		fmt.Sprintf("explain %s:%d", lighthouse, last+1):       fmt.Sprintf("%s has only %d lines", lighthouse, last),
		"explain AGENTS.md:1":                                  "AGENTS.md:1 is not between the markers",
		"explain AGENTS.md:9999":                               "AGENTS.md:9999 is not between the markers",
		"explain AGENTS.md:9 AGENTS.md:10":                     `unexpected argument "AGENTS.md:10"`,
		"explain --target claude-md":                           "--target is for a repository without a manifest, and explain needs one",
		"explain --process " + p.source + " --offline":         "--process is for a repository without a manifest",
		"explain --digests-only":                               "--digests-only belongs to check",
		"explain --offline --source " + p.source:               "--offline cannot be used with --source",
		"explain AGENTS.md:9 --source " + t.TempDir():          "explain stopped:\n",
		"explain AGENTS.md:9 --source " + p.source + " --nope": "flag provided but not defined: -nope",
	} {
		p.run(2, command, want)
	}

	// Every way to the source, with the line before and after the arguments.
	want := " is in §1, tickets\n  text     process/process.md:"
	p.run(0, "explain AGENTS.md:11", want)
	p.run(0, "explain --source "+p.source+" ./AGENTS.md:11", want)
	p.server.Close()
	p.run(0, "explain AGENTS.md:11 --offline", want)
	if p.state() != state {
		t.Error("explain changed something")
	}

	// A file that is not what the source gives has other lines. The other file can still be explained.
	const differs = lighthouse + " is not what the commit in .bahamas.lock compiles to"
	p.replace(p.path(lighthouse), "Every change", "No change")
	p.run(2, "explain --offline "+lighthouse+":9", differs, "bahamas check shows the difference")
	p.run(0, "explain --offline", "\nLeft out:\n") // it names no line of a file
	p.run(0, "explain --offline AGENTS.md:11", want)
	if err := os.Remove(p.path(lighthouse)); err != nil {
		t.Fatal(err)
	}
	p.run(2, "explain --offline "+lighthouse+":9", lighthouse+" does not exist; run bahamas sync")
	p.replace(p.path("AGENTS.md"), "<!-- bahamas:process-end -->", "")
	p.run(2, "explain --offline AGENTS.md:11", "AGENTS.md is not what the commit in .bahamas.lock compiles to")

	p.replace(p.path(".bahamas.toml"), "files.toml", "bare.toml")
	p.run(2, "explain --offline", "[source] in .bahamas.toml is not the one in .bahamas.lock; run bahamas upgrade")
}

// What the example does not have: tools without a row or unavailable where a text has an else, and a part
// that goes on in the next file.
func TestExplainElse(t *testing.T) {
	p := newProject(t)
	p.change("bindings/files.toml", `ci = "unavailable"`, "\"ci.status\" = \"github\"\n\"ci.runs\" = \"unavailable\"\n\"codehost.merge_state\" = \"unavailable\"")
	edit(t, filepath.Join(p.source, "process/process.md"), func(s string) string {
		return s + "- {{ci.name else \"CI\"}} runs.\n<!-- bahamas:if tags=\"translations\" -->\nx\n"
	})
	edit(t, filepath.Join(p.source, "process/releases.md"), func(s string) string { return "y\n<!-- bahamas:end -->\n\n" + s })
	p.git("mv", "process/releases.md", "process/a.md") // the list is in the order of the process, not of the alphabet
	p.change("process/process.toml", "releases.md", "a.md")
	p.commit()
	p.run(0, "upgrade")
	p.run(0, "explain", "\n  process/process.md:67 to process/a.md:1: tags not set: translations\n    x\n  process/a.md:24: ")
	for text, want := range map[string]string{
		"- CI runs.":                "{{ci.name}}: its else text, because bindings/files.toml has no row for ci\n",
		"  set `state: done`":       "\n             and in it codehost.merge_state: row codehost.merge_state of bindings/files.toml says unavailable\n",
		"- Do not push to a merged": "\n  uses     -\n  dropped  note {{codehost.merge_state.note.before_push}}: nobody supplies it, so its else text stands there\n",
	} {
		before, _, ok := strings.Cut(p.read(lighthouse), text)
		if !ok {
			t.Fatalf("no %q in\n%s", text, p.read(lighthouse))
		}
		p.run(0, fmt.Sprintf("explain %s:%d", lighthouse, strings.Count(before, "\n")+1), want)
	}
}

// A checkout on Windows can have CRLF, which is no difference.
func TestExplainCRLF(t *testing.T) {
	p := newProject(t)
	p.run(0, "upgrade")
	want := p.run(0, "explain "+lighthouse+":20")
	edit(t, p.path(lighthouse), func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") })
	if got := p.run(0, "explain "+lighthouse+":20"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
