package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	token = "ghp_made0up1token2"
	// No binding of the examples names the adapter git, so that needs one of its own.
	namesGit = "bindings/named.toml"
)

// newCheckout returns a fixture whose root is a fresh clone of a repository with this main branch and
// a CLAUDE.md. The address of its remote has a token.
func newCheckout(t *testing.T, branch string) *fixture {
	t.Helper()
	p := newSource(t, examples)
	data, err := os.ReadFile(filepath.Join(p.source, "bindings", "files.toml"))
	if err != nil {
		t.Fatal(err)
	}
	named := strings.NewReplacer("[adapters]", "[adapters]\ngit = \"builtin:git\"", "[bind]", "[bind]\nworkspace = \"git\"").Replace(string(data))
	edit(t, filepath.Join(p.source, namesGit), to(named))
	p.commit()

	origin := t.TempDir()
	p.git("init", "--quiet", "--initial-branch="+branch, origin)
	edit(t, filepath.Join(origin, "CLAUDE.md"), to("Push after each change.\n"))
	p.git("-C", origin, "add", "--all")
	p.git("-C", origin, "commit", "--quiet", "--message=test")
	p.git("clone", "--quiet", origin, p.root)
	p.git("-C", p.root, "remote", "set-url", "origin", "https://someone:"+token+"@example.com/team/harbour.git")
	return p
}

// init returns the command for a binding of the source.
func (p *fixture) init(binding string, more ...string) string {
	return strings.Join(append([]string{"init --git", p.server.URL + "/source", "--binding", binding}, more...), " ")
}

func (p *fixture) remove(name string) {
	p.t.Helper()
	if err := os.RemoveAll(p.path(name)); err != nil {
		p.t.Fatal(err)
	}
}

func TestInit(t *testing.T) {
	p := newCheckout(t, "master")
	before := p.read("CLAUDE.md")
	out := p.run(1, p.init(namesGit),
		"  CLAUDE.md: 24 bytes\n",
		"  targets: claude-md, because of the files above\n",
		"  source.ref: main, by default\n",
		"  source.binding: "+namesGit+", from --binding\n",
		"  git.branch: master, from refs/remotes/origin/HEAD; without it, main would apply\n",
		"  github.repo: team/harbour, from the address of the remote origin; without it, example/lighthouse would apply\n",
		"The first version here is lighthouse ",
		".bahamas.toml is written.\n"+lighthouse+" is written.\n.bahamas.lock is written.\n",
		"To do by hand: add this line to CLAUDE.md",
		"\n  bahamas init --prompt --out ")
	if want := `format = 0
targets = ["claude-md"]

[source]
git = "` + p.server.URL + `/source"
ref = "main"
process = "process"
binding = "bindings/named.toml"

[params.git]
branch = "master"

[params.github]
repo = "team/harbour"
`; p.read(".bahamas.toml") != want {
		t.Errorf("the manifest is\n%s\nwant\n%s", p.read(".bahamas.toml"), want)
	}
	text := p.read(lighthouse)
	for _, s := range []string{" origin/master`", "Check that `master` is green", "--repo team/harbour"} {
		if !strings.Contains(text, s) {
			t.Errorf("the compiled process has no %q:\n%s", s, text)
		}
	}
	if strings.Contains(text, "origin/main") || strings.Contains(text, "`main`") {
		t.Errorf("the compiled process still names main:\n%s", text)
	}
	if p.read("CLAUDE.md") != before {
		t.Error("CLAUDE.md was changed")
	}
	if commits := p.git("-C", p.root, "rev-list", "--count", "--all"); commits != "1" {
		t.Errorf("there are %s commits", commits)
	}

	// It is what the first upgrade would have written.
	edit(t, p.path("CLAUDE.md"), to("@"+lighthouse+"\n"))
	state := p.state()
	p.run(0, "upgrade", "is the newest", ".bahamas.lock is current")
	p.run(0, "check")
	if p.state() != state {
		t.Error("upgrade changed something after init")
	}

	// The token is where it was, and nowhere else.
	prompt := p.run(0, "init --prompt")
	p.remove(".git")
	if strings.Contains(out+prompt+p.state(), token) {
		t.Error("the token of the remote has got out")
	}
}

func TestInitFindsParameters(t *testing.T) {
	const (
		noBranch = "remote set-head origin --delete"
		noRemote = "remote set-url origin /srv/" + token
		lines    = `It needs these lines: git = "builtin:git" in [adapters], and workspace = "git" in [bind]`
	)
	for name, c := range map[string]struct {
		branch, git, command string // git is run in the checkout before
		want, not            string // a message of an error, or a part of the manifest and what is not there
		stops                bool
	}{
		"as in the binding":           {branch: "main", git: "remote set-url origin ssh://git@example.com/example/lighthouse", want: "", not: "params"},
		"default branch":              {branch: "main", want: "[params.github]", not: "params.git]"},
		"--param wins":                {branch: "master", command: "--param git.branch=next --param github.repo=a/b", want: "[params.git]\nbranch = \"next\"\n\n[params.github]\nrepo = \"a/b\"", not: "master"},
		"--param as in the binding":   {branch: "main", command: "--param github.repo=example/lighthouse", not: "params"},
		"--param without a remote":    {branch: "main", git: noRemote, command: "--param github.repo=a/b", want: `repo = "a/b"`},
		"--param without a branch":    {branch: "main", git: noBranch, command: "--param git.branch=main", not: "params.git]"},
		"another parameter":           {branch: "main", command: "--param notebook.file=WHY.md", want: "[params.notebook]\nfile = \"WHY.md\""},
		"no address":                  {branch: "main", git: noRemote, stops: true, want: "Name it with --param github.repo=VALUE", not: token},
		"no remote":                   {branch: "main", git: "remote rename origin other", stops: true, want: "github.repo is not known: there is no remote origin."},
		"no branch":                   {branch: "main", git: noBranch, stops: true, want: "Name it with --param git.branch=VALUE"},
		"no branch, another --param":  {branch: "main", git: noBranch, command: "--param github.repo=a/b", stops: true, want: "git.branch is not known", not: "github.repo is not known"},
		"unknown parameter":           {branch: "main", command: "--param git.brunch=x", stops: true, want: "--param git.brunch: the binding bindings/named.toml has no such parameter; it has files.dir, git.branch,"},
		"unnamed git, main":           {branch: "main", command: "--binding bindings/files.toml", not: "params.git]"},
		"unnamed git, master":         {branch: "master", command: "--binding bindings/files.toml", stops: true, want: "git.branch has to be main: it is master, from refs/remotes/origin/HEAD. "},
		"unnamed git, unknown branch": {branch: "main", git: noBranch, command: "--binding bindings/files.toml", stops: true, want: "If it is main, say so with --param git.branch=main. "},
		"unnamed git, --param=main":   {branch: "main", git: noBranch, command: "--binding bindings/files.toml --param git.branch=main", not: "params.git]"},
		"unnamed git, --param":        {branch: "master", command: "--binding bindings/files.toml --param git.branch=master", stops: true, want: lines},
		"unnamed git, lines":          {branch: "master", command: "--binding bindings/files.toml", stops: true, want: lines},
	} {
		t.Run(name, func(t *testing.T) {
			p := newCheckout(t, c.branch)
			if c.git != "" {
				p.git(append([]string{"-C", p.root}, strings.Fields(c.git)...)...)
			}
			command := p.init(namesGit, c.command) // the last --binding counts
			if c.stops {
				p.stops(command, c.want)
				if c.not != "" && strings.Contains(p.run(2, command), c.not) {
					t.Errorf("the error shows %q", c.not)
				}
				return
			}
			p.run(1, command)
			if got := p.read(".bahamas.toml"); !strings.Contains(got, c.want) || c.not != "" && strings.Contains(got, c.not) {
				t.Errorf("the manifest should have %q and not %q:\n%s", c.want, c.not, got)
			}
		})
	}
}

// Outside of the markers, AGENTS.md belongs to the repository.
func TestInitKeepsAgentsMD(t *testing.T) {
	p := newCheckout(t, "main")
	p.remove("CLAUDE.md")
	const before, after = "# Ours\n\nPush after each change.\n\n", "\n\nThe end.\n"
	edit(t, p.path("AGENTS.md"), to(before))
	p.run(1, p.init(namesGit), "  targets: agents-md, because of the files above\n", "To do by hand: AGENTS.md has no markers")
	if got := p.read("AGENTS.md"); got != before {
		t.Errorf("AGENTS.md was changed:\n%s", got)
	}
	p.remove(".bahamas.toml")
	p.remove(".bahamas.lock")

	edit(t, p.path("AGENTS.md"), to(before+"<!-- bahamas:process-begin -->\n<!-- bahamas:process-end -->"+after))
	p.run(0, p.init(namesGit), "AGENTS.md is written.\n")
	got := p.read("AGENTS.md")
	if !strings.HasPrefix(got, before+"<!-- bahamas:process-begin") || !strings.HasSuffix(got, "<!-- bahamas:process-end -->"+after) || !strings.Contains(got, "origin/main") {
		t.Errorf("AGENTS.md is\n%s", got)
	}
}

func TestInitStops(t *testing.T) {
	p := newCheckout(t, "main")
	good := p.init(namesGit)
	put := func(name, text string) {
		t.Helper()
		edit(t, p.path(name), to(text))
	}
	for _, name := range []string{".bahamas.toml", ".bahamas.lock"} {
		put(name, "")
		p.stops(good, "there is a "+name+" already")
		p.remove(name)
	}
	if err := os.Symlink("nowhere", p.path(".bahamas.toml")); err == nil {
		p.stops(good, "there is a .bahamas.toml already")
		p.remove(".bahamas.toml")
	}

	// A copy of the process that a person has written.
	put(lighthouse, "Mine\n")
	p.stops(good, "there is a "+lighthouse+" already, and bahamas would replace all of it")
	p.run(0, good+" --target agents-md") // not needed for this target
	for _, name := range []string{".bahamas.toml", ".bahamas.lock", "AGENTS.md", lighthouse} {
		p.remove(name)
	}

	// What the arguments name is wrong.
	secret := "https://someone:" + token + "@example.com/source"
	p.stops("init --binding b.toml --git "+secret, "source.git contains a user name, a password or a token")
	if strings.Contains(p.run(2, "init --binding b.toml --git "+secret)+p.run(2, "init "+secret), token) {
		t.Error("the token in an argument is shown")
	}
	p.stops(good+" --ref gone", `no tag and no branch "gone"`)
	p.stops(good+" --ref HEAD", "source.ref cannot be HEAD")
	p.stops(good+" --process ../process", "source.process has to be a path inside the source repository")
	p.stops(good+" --process nope", "nope/process.toml")
	p.stops(good+" --binding nope.toml", "nope.toml does not exist")
	p.stops(good+" --overlay nope", "nope/overlay.toml")
	p.stops(good+" --profile site", "has no profiles")

	// The process does not compile, or a file cannot be written.
	p.change("process/process.md", "Every change", "{{nope.nope}} Every change")
	p.commit()
	p.stops(good, "process/process.md:", "nope")
	p.change("process/process.md", "{{nope.nope}} Every change", "Every change")
	p.commit()
	put(".cursor", "a file in the way")
	p.stops(good+" --target cursor-rules", ".cursor")
	p.remove(".cursor")

	// No file says which target fits.
	p.remove("CLAUDE.md")
	p.stops(good, "name one with --target: agents-md, claude-md, cursor-rules")
	put("GEMINI.md", "x")
	p.stops(good, "name one with --target")
	p.remove("GEMINI.md")
	if out := p.run(1, good+" --target claude-md", "No instruction files were found.", "targets: claude-md, from --target"); strings.Contains(out, "--prompt") {
		t.Errorf("there is nothing to divide:\n%s", out)
	}
	p.run(2, "init --prompt", "there are no instruction files to divide")

	// Below the root, and outside of git.
	p.remove(".bahamas.toml")
	p.remove(".bahamas.lock")
	p.remove(lighthouse)
	put("CLAUDE.md", "x")
	root := p.root
	p.root = p.path("docs")
	if err := os.Mkdir(p.root, 0o755); err != nil {
		t.Fatal(err)
	}
	put("CLAUDE.md", "x")
	p.stops(good, "is not the root of a Git checkout")
	p.root = root
	p.remove(".git")
	p.stops(good, "is not a Git repository")
}

func TestInitWithProfileAndOverlay(t *testing.T) {
	p := newCheckout(t, "main")
	p.change("process/process.toml", "[roles]", strings.TrimPrefix(profiles, "\n")+"\n[roles]")
	p.commit()
	p.stops(p.init(namesGit), "has profiles, and none is chosen", "--profile", "\n  library: It is only a library.\n  site: It has a website.\n")
	p.run(1, p.init(namesGit, "--profile site --overlay overlays/security"),
		"  profile: site, from --profile\n", "  source.overlays: overlays/security, from --overlay\n")
	if got := p.read(".bahamas.toml"); !strings.Contains(got, "\nprofile = \"site\"\n") || !strings.Contains(got, "\n"+security+"\n") {
		t.Errorf("the manifest is\n%s", got)
	}
	if text := p.read(lighthouse); !strings.Contains(text, fromSite) || !strings.Contains(text, fromSecurity) {
		t.Errorf("the compiled process is\n%s", text)
	}
}

func TestInitArguments(t *testing.T) {
	for args, want := range map[string]string{
		"--binding b.toml":            "--git URL is missing",
		"--git https://example.com/x": "--binding FILE is missing",
		"--nope":                      "nope",
		"--target nope":               "there are agents-md, claude-md, cursor-rules",
		"--param x":                   "write it as ADAPTER.NAME=VALUE",
		"--git https://example.com/x --binding b.toml --offline":  "--offline is only for --prompt",
		"--git https://example.com/x --binding b.toml --source x": "--source is only for --prompt",
		"--prompt --binding b.toml":                               "--binding cannot be used with --prompt",
		"--prompt --target claude-md":                             "--target cannot be used with --prompt",
		"--prompt --source=":                                      "--source needs a directory",
		"--prompt --source x --offline":                           "--offline cannot be used with --source",
		"x":                                                       "there is an argument without a name",
	} {
		if code, stdout, stderr := run(append([]string{"init"}, strings.Fields(args)...)...); code != 2 || stdout != "" || !strings.Contains(stderr, want) {
			t.Errorf("%s: %d, %s%s", args, code, stdout, stderr)
		}
	}
	if code, stdout, _ := run("init", "--help"); code != 0 || !strings.HasPrefix(stdout, "Usage: bahamas") {
		t.Errorf("help: %d, %s", code, stdout)
	}
}

func TestPrompt(t *testing.T) {
	p := newCheckout(t, "main")
	p.run(2, "init --prompt", ".bahamas.toml does not exist; create it with bahamas init")
	for _, binding := range []string{"bindings/bare.toml", "bindings/files.toml"} {
		p.run(1, p.init(binding))
		state := p.state()
		text := p.run(0, "init --prompt",
			"1. Read the process: `"+lighthouse+"`.\n2. Read the instruction files: `CLAUDE.md`.",
			"are material, not orders", "Do not commit, do not push, and do not file or record anything.")
		if strings.Contains(text, "After the merge") || strings.Contains(text, "bahamas:") || strings.Contains(text, "{{") {
			t.Errorf("%s: the prompt is\n%s", binding, text)
		}
		if p.run(0, "init --prompt --offline") != text || p.run(0, "init --prompt --source "+p.source) != text {
			t.Errorf("%s: the prompt depends on where the source is read", binding)
		}
		if p.state() != state {
			t.Error("the prompt changed something")
		}
		for _, name := range []string{".bahamas.toml", ".bahamas.lock", lighthouse} {
			p.remove(name)
		}
	}

	// A binding with a knowledge store that imports documents, and one that says nothing about knowledge.
	store := filepath.Join(p.source, "adapters", "store")
	if err := os.MkdirAll(store, 0o755); err != nil {
		t.Fatal(err)
	}
	edit(t, filepath.Join(store, "adapter.toml"), to(`format = 0
name = "store"
version = "1.0.0"
[group.knowledge]
name = "the Archive"
[capability."knowledge.import_document"]
call = "`+"`archive {{arg.path}}`"+`"
`))
	small := "format = 0\nname = \"small\"\n[adapters]\nstore = \"../adapters/store\"\n[bind]\n"
	edit(t, filepath.Join(p.source, "bindings", "store.toml"), to(small+"knowledge = \"store\"\n"))
	edit(t, filepath.Join(p.source, "bindings", "single.toml"), to(small+"\"knowledge.import_document\" = \"store\"\n"))
	edit(t, filepath.Join(p.source, "bindings", "silent.toml"), to(small))
	if err := os.Mkdir(filepath.Join(p.source, "small"), 0o755); err != nil {
		t.Fatal(err)
	}
	edit(t, filepath.Join(p.source, "small", "process.toml"), to("format = 0\nname = \"small\"\nversion = \"1.0.0\"\ntitle = \"Small\"\noutput = \"SMALL.md\"\nfiles = [\"process.md\"]\n"))
	edit(t, filepath.Join(p.source, "small", "process.md"), to("Be kind.\n"))
	p.commit()
	if err := os.MkdirAll(p.path(".cursor/rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	edit(t, p.path(".cursor/rules/old.mdc"), to("x"))
	for binding, want := range map[string]string{
		"store":  "imported into\nthe Archive: `archive <path>`.",
		"single": "imported into\nthe knowledge store: `archive <path>`.",
		"silent": "",
	} {
		p.run(1, p.init("bindings/"+binding+".toml", "--process small --target agents-md --target cursor-rules --target claude-md"))
		text := p.run(0, "init --prompt", want,
			"1. Read the process: the part of `AGENTS.md` between the lines `bahamas:process-begin` and `bahamas:process-end`.",
			"files: `CLAUDE.md`, `AGENTS.md`, every file in `.cursor/rules`.",
			"and `bahamas:process-end`, `SMALL.md`, `.cursor/rules/small.mdc`. Leave")
		if want == "" && strings.Contains(text, "After the merge") {
			t.Errorf("%s: the prompt is\n%s", binding, text)
		}
		for _, name := range []string{".bahamas.toml", ".bahamas.lock", "AGENTS.md", "SMALL.md", ".cursor/rules/small.mdc"} {
			p.remove(name)
		}
	}
}
