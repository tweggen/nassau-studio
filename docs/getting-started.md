# Getting started

You write a small process, say which tools you use, and compile both into the files that coding agents read. It takes
about ten minutes. Every file and command of steps 2 to 4, and of step 6 up to its `check`, is run by a test, exactly as
printed here. Only the ids of commits differ.

## 1. Install

Download the binary for your system from the [releases](https://github.com/tweggen/nassau-studio/releases). On Linux with
an Intel or AMD processor:

```bash
VERSION=v0.3.0
curl -fsSLO "https://github.com/tweggen/nassau-studio/releases/download/$VERSION/bahamas_${VERSION}_linux_amd64"
curl -fsSL "https://github.com/tweggen/nassau-studio/releases/download/$VERSION/SHA256SUMS" | sha256sum --check --ignore-missing
mkdir -p ~/.local/bin
install -m 755 "bahamas_${VERSION}_linux_amd64" ~/.local/bin/bahamas
bahamas version
```

If the last command is not found, add `~/.local/bin` to your `PATH`.

There are also files for `linux_arm64`, for macOS (`darwin_amd64`, `darwin_arm64`) and for Windows
(`windows_amd64.exe`, `windows_arm64.exe`). The commands above are for Linux; on another system, download the file, compare
its SHA-256 with the one in `SHA256SUMS`, and put it into your `PATH` as `bahamas`.

The releases are for evaluation: they are not signed yet, and the formats may still change.

## 2. Write the process

Work in the root of a repository. The process gets a directory with two files.

`process/process.toml`:

```toml
format = 0
name = "harbour"
version = "1.0.0"
title = "How we work"
output = "HARBOUR-PROCESS.md"
files = ["process.md"]

[roles]
reviewer = "someone who did not write the change"
```

`process/process.md`:

```markdown
# How we work

## Tickets
<!-- bahamas:section id=tickets -->

1. Find something to do in {{tracker.name}}: {{tracker.next}}.
1. Claim it: {{tracker.claim}}. {{tracker.claim.note.holder}}
1. When you are done, open a pull request ({{ref.changes}}) and close the ticket after the merge:
   {{tracker.set_state state=done}}. {{tracker.set_state.note.merge_guard}}

## Changes
<!-- bahamas:section id=changes -->

- Every change gets a pull request: {{codehost.open_pr}}. It is reviewed by {{roles.reviewer}}.
- Before you change something odd, find out why it is odd: {{knowledge.ask}}.
```

The text says *what* happens, such as `tracker.claim`, and names no tool. All capabilities are in the
[vocabulary](reference/vocabulary.md), and the format is described in [the process source](reference/process-source.md).

## 3. Choose the tools

`bindings/github.toml`:

```toml
format = 0
name = "github"

[adapters]
github = "builtin:github"
notes = "builtin:bare"

[bind]
tracker = "github"
codehost = "github"
knowledge = "notes"

[params.github]
repo = "example/harbour"
```

An [adapter](reference/adapters.md) says how a tool does something. The [binding](reference/bindings.md) says which adapter
is used for what. Here tickets and pull requests are on GitHub, and decisions are in the file
`docs/DECISIONS.md`, which you create with the first decision.

## 4. Compile

```bash
bahamas sync --process process --binding bindings/github.toml --target claude-md --target agents-md
```

```text
AGENTS.md is written.
HARBOUR-PROCESS.md is written.

To do by hand: create CLAUDE.md with this line, or Claude Code will not load HARBOUR-PROCESS.md:

@HARBOUR-PROCESS.md
```

The exit code is 1, because something is left for you: `CLAUDE.md` is your file, and Bahamas does not change it.

`CLAUDE.md`:

```markdown
# Harbour

@HARBOUR-PROCESS.md
```

Now everything is in place:

```bash
bahamas check --process process --binding bindings/github.toml --target claude-md --target agents-md
```

```text
AGENTS.md is current.
HARBOUR-PROCESS.md is current.
```

The exit code is 0.

Read `HARBOUR-PROCESS.md`: it contains the commands of your tools. Commit it together with `AGENTS.md`, `CLAUDE.md`, the
process and the binding.

## 5. Check in CI

Run the same `check` in CI. It fails when somebody edits a compiled file by hand, or changes the process without compiling
it. For GitHub Actions, as a step after the checkout. Put in the checksum of `bahamas_v0.3.0_linux_amd64` from `SHA256SUMS`,
so that nobody can exchange the binary unnoticed:

```yaml
- run: |
    curl -fsSL -o bahamas "https://github.com/tweggen/nassau-studio/releases/download/v0.3.0/bahamas_v0.3.0_linux_amd64"
    echo "<CHECKSUM>  bahamas" | sha256sum --check --strict
    chmod +x bahamas
    ./bahamas check --process process --binding bindings/github.toml --target claude-md --target agents-md
```

## 6. Use the process in several repositories

So far the process is in the repository that uses it. For more than one, give it a repository of its own, here
`https://github.com/example/process`, with the directories `process` and `bindings` as they are. Each repository that uses
it then has a manifest, which says where the process comes from. Bahamas reads it with your installed `git` (2.29 or
newer) and your credentials.

`.bahamas.toml`:

```toml
format = 0
targets = ["agents-md", "claude-md"]

[source]
git = "https://github.com/example/process"
ref = "main"
process = "process"
binding = "bindings/github.toml"

[params.github]
repo = "example/harbour"
```

`ref` is a branch or a tag. Under `params` is what differs between your repositories; it wins over the binding.

```bash
bahamas upgrade
```

```text
The first version here is harbour 1.0.0 (commit 4f2a9c81d07e).
AGENTS.md is current.
HARBOUR-PROCESS.md is current.
.bahamas.lock is written.
```

The exit code is 0. The two files are current because step 4 has compiled the same text. The new file `.bahamas.lock` says
exactly which commit was compiled. In a repository that has none of these files yet, the first `upgrade` writes them and
asks for the line in `CLAUDE.md`, as `sync` did in step 4.

```bash
bahamas check
```

```text
AGENTS.md is current.
HARBOUR-PROCESS.md is current.
.bahamas.lock is current.
```

The exit code is 0. Commit the manifest, the lock and the compiled files. The directories `process` and `bindings` are not
needed here any more, but keep them until you have done step 7.

From now on:

- **The process has changed:** run `bahamas upgrade` in each repository and open a pull request with the result. Until then
  a repository keeps its version. A new major version needs `bahamas upgrade --major`.
- **`check` asks the server** whether the branch or tag in the manifest contains the commit in the lock, so it finds a
  process that nobody has merged. Without a network, use `bahamas check --offline`, which leaves this out.
- **You have changed `targets`, `tags` or `params`,** or somebody has edited a compiled file: run `bahamas sync`. It stays
  at the commit in the lock.

**In CI,** keep the download from step 5 and replace its last line, the `check`, by one of these:

- **CI can read the repository of the process.** Check it out beside the files, with its history, because the lock can
  name an older commit. If it is private, the checkout also needs a key or a token that can read it.

  ```yaml
  - uses: actions/checkout@v7
    with:
      repository: example/process
      path: process-source
      fetch-depth: 0
      persist-credentials: false
  - run: ./bahamas check --source process-source
  ```

- **CI cannot read it,** for example in a public repository with a private process: run `./bahamas check --digests-only`. It
  finds an edited file, but it believes the lock. So also run the full `bahamas check` regularly in a place that can read
  both.

[The manifest and the lock](reference/manifest.md) describes both files.

## 7. Replace a tool

Suppose you give up GitHub Issues for a tool of your own that has no adapter yet. [Writing an adapter](writing-an-adapter.md)
goes on from here, with the directories `process` and `bindings` that you still have. Only the binding changes, not the
process.

Afterwards,

- **without a manifest,** name the new binding in the `check` of your CI too;
- **with a manifest,** add the new directory `adapters` and the new binding to the repository of the process. Then name
  that binding in `.bahamas.toml` and run `bahamas upgrade`. Until then `bahamas check` reports a difference, because the
  lock still belongs to the old binding.

## Which targets?

| Your repository | Targets |
|---|---|
| is used with Claude Code and other agents | `claude-md` and `agents-md` |
| is used with Claude Code only | `claude-md` |
| has a `CLAUDE.md` and an `AGENTS.md` that are the same file | `agents-md` |
| is used with Cursor only, and has no `AGENTS.md` | `cursor-rules` |

- Choose as few as you need. Some agents read several of these files and would see the process twice.
- **Many agents read the same `AGENTS.md`.** If a binding has its own wording for a role in `targets.agents-md.roles`, it
  must not name a model or a type of agent, because it would be wrong for all others.

[`commands.md`](reference/commands.md) has all the details.

[`examples/process`](https://github.com/tweggen/nassau-studio/tree/main/examples/process) is a larger process that uses every feature.
