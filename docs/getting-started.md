# Getting started

You write a small process, say which tools you use, and compile both into the files that coding agents read. It takes
about ten minutes. A test writes every file of steps 2 to 4, 6 and 7, and runs every command whose output is shown, exactly
as printed here. Only the ids of commits differ.

**If your organisation already has a process** in a repository of its own, install Bahamas (step 1) and go on with
[step 7](#7-bring-the-process-into-an-existing-repository).

## 1. Install

Every [release](https://github.com/tweggen/nassau-studio/releases) has a binary for each system, a file with their
checksums, and a signature of that file. On Linux with an Intel or AMD processor, in an empty directory:

```bash
VERSION=v0.5.0
URL="https://github.com/tweggen/nassau-studio/releases/download/$VERSION"
echo 'bahamas namespaces="bahamas-release" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFD71HB4RO5Qkz9qv+u5HEVaiujAf9fX1cl9h9txoaXa' > signers
curl -fsSL --remote-name-all "$URL/bahamas_${VERSION}_linux_amd64" "$URL/SHA256SUMS" "$URL/SHA256SUMS.sig" &&
  ssh-keygen -Y verify -f signers -I bahamas -n bahamas-release -s SHA256SUMS.sig < SHA256SUMS &&
  sha256sum --check --ignore-missing SHA256SUMS &&
  mkdir -p ~/.local/bin &&
  install -m 755 "bahamas_${VERSION}_linux_amd64" ~/.local/bin/bahamas &&
  bahamas version
```

It prints `Good "bahamas-release" signature for bahamas` with the fingerprint
`SHA256:KOlXsyAwY2iomNYhtcHr2pMf3b0HWg0ZOHDUpWYBdnk`, an `OK` for the binary, and its version. If the signature or the
checksum does not fit, it stops before it installs anything. The downloaded binary is still in the directory then: delete
it, and do not run it. The long line is the key of the owner of Bahamas, who signs each release. `ssh-keygen` is part of
OpenSSH, and has to be version 8.1 or newer. If only the last command is not found, add `~/.local/bin` to your `PATH`.

There are also files for `linux_arm64`, for macOS (`darwin_amd64`, `darwin_arm64`) and for Windows
(`windows_amd64.exe`, `windows_arm64.exe`):

- **On macOS,** write the name of your file and `shasum -a 256` instead of `sha256sum`.
- **On Windows,** or if a command is missing, download your file, `SHA256SUMS` and `SHA256SUMS.sig`, and write the file
  `signers` with the text between the quotes above. Run the line with `ssh-keygen`, without the `&&`, in Git Bash or in
  `cmd`; PowerShell has no `<`. Then compare the SHA-256 of your file with the one in `SHA256SUMS`, and put it into your
  `PATH` as `bahamas`, or `bahamas.exe` on Windows.

[Checking a release](releasing.md#checking-a-release) says what the signature shows, and how to repeat the build. The
formats may still change. `v0.3.0` and older versions are not signed.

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

Run the same `check` in CI. It fails when somebody edits a compiled file by hand, or changes the process without
compiling it. For GitHub Actions, as a step after the checkout. Put in the checksum of `bahamas_v0.5.0_linux_amd64` from
the `SHA256SUMS` that you have verified in step 1, so that nobody can exchange the binary unnoticed:

```yaml
- run: |
    curl -fsSL -o bahamas "https://github.com/tweggen/nassau-studio/releases/download/v0.5.0/bahamas_v0.5.0_linux_amd64"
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
exactly which commit was compiled.

```bash
bahamas check
```

```text
AGENTS.md is current.
HARBOUR-PROCESS.md is current.
.bahamas.lock is current.
```

The exit code is 0. Commit the manifest, the lock and the compiled files. The directories `process` and `bindings` are not
needed here any more, but keep them until you have done step 9.

To find out why a line is there, ask for its origin:

```bash
bahamas explain HARBOUR-PROCESS.md:8
```

```text
HARBOUR-PROCESS.md:8 is in §1, tickets
  text     process/process.md:7, harbour 1.0.0, commit 4f2a9c81d07e
  only if  -
  uses     {{tracker.claim}}: row tracker of bindings/github.toml, adapter github 0.3.0
               repo: params.github of .bahamas.toml
           {{tracker.claim.note.holder}}: row tracker of bindings/github.toml, adapter github 0.3.0
               repo: params.github of .bahamas.toml
  dropped  -
```

The exit code is 0. So the sentence is in `process/process.md`, its commands come from the adapter `github`, and the name of
the repository is in your manifest. `bahamas explain` without a line lists what is not in the files, and why.

From now on:

- **The process has changed:** run `bahamas upgrade` in each repository and open a pull request with the result. Until then
  a repository keeps its version. A new major version needs `bahamas upgrade --major`.
- **`check` asks the server** whether the branch or tag in the manifest contains the commit in the lock, so it finds a
  process that nobody has merged. Without a network, use `bahamas check --offline`, which leaves this out.
- **You have changed `targets`, `profile`, `tags` or `params`,** or somebody has edited a compiled file: run `bahamas sync`. It stays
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

## 7. Bring the process into an existing repository

The process of step 6 now also has to apply in `https://github.com/example/lantern`. That repository already tells its
agents what to do, and some of it is about how work is done.

`CLAUDE.md`:

```markdown
# Lantern

Lantern shows the weather. Build it with `make`.

Write everything that has to be done into `TODO.txt`.
```

In the root of a clone, on a new branch:

```bash
bahamas init --git https://github.com/example/process --binding bindings/github.toml
```

```text
Instruction files:
  CLAUDE.md: 115 bytes

Chosen for .bahamas.toml:
  targets: claude-md, because of the files above
  source.git: https://github.com/example/process, from --git
  source.ref: main, by default
  source.process: process, by default
  source.binding: bindings/github.toml, from --binding
  git.branch: main, from refs/remotes/origin/HEAD; it applies without a line in the manifest
  github.repo: example/lantern, from the address of the remote origin; without it, example/harbour would apply

The first version here is harbour 1.0.0 (commit 4f2a9c81d07e).
.bahamas.toml is written.
HARBOUR-PROCESS.md is written.
.bahamas.lock is written.

To do by hand: add this line to CLAUDE.md, between blank lines and outside of code and comments, or Claude Code will not load HARBOUR-PROCESS.md:

@HARBOUR-PROCESS.md

The old instructions still say in their own words how work is done. This prints a prompt for an agent that divides them:
  bahamas init --prompt
```

`--git` is the repository of the process, and `--binding` is the file in it that says which tools you use. Whoever maintains
the process knows both. The exit code is 1, because something is left for you. `init` has written the manifest and then done the first `upgrade`.
It has found the name of the repository in the address of its remote `origin`, and the target in the files that are there.
Check these values: in a clone of a fork, for example, the name is that of the fork.

Put the line into your file, as `init` says:

`CLAUDE.md`:

```markdown
# Lantern

@HARBOUR-PROCESS.md

Lantern shows the weather. Build it with `make`.

Write everything that has to be done into `TODO.txt`.
```

```bash
bahamas check
```

```text
HARBOUR-PROCESS.md is current.
.bahamas.lock is current.
```

The exit code is 0.

**Now the old rules have to go,** or agents read two answers to one question: here the process keeps tickets on GitHub, and
the old text keeps them in a file. In a short file you see that yourself. For a long one, `bahamas init --prompt` prints a
prompt. Give it to a coding agent in this repository. The agent then

- leaves what is about your code, and keeps what is stricter than the process or adds to it;
- removes what the process already says, and moves long texts about one component into the documents about them;
- leaves what contradicts the process, and asks you;
- ends with a table of what was removed or moved, and of its questions. It does not commit anything.

Compare the table with the changes, answer the questions, and put the table into the pull request. An agent can overlook
a rule, and the files may contain text that others have written. So let it work with the permissions that you would give
it for any other change.

Commit `.bahamas.toml`, `.bahamas.lock`, `HARBOUR-PROCESS.md` and the files that you have changed. The end of
[step 6](#6-use-the-process-in-several-repositories) says what to do when the process changes, and how CI checks the files.

If `init` stops, it has written nothing and says why. Three cases are common:

- **There is no `CLAUDE.md`, `AGENTS.md` or Cursor rule yet:** [choose a target](#which-targets) with `--target`.
- **The main branch is not called `main`:** the binding has to name the adapter `git`, with `git = "builtin:git"` under
  `[adapters]` and `workspace = "git"` under `[bind]`. `init` then sets the parameter `branch` of this repository. In the
  text of the process, write `{{workspace.main_branch}}` instead of the name.
- **The checkout does not know its main branch,** for example because it was not cloned: run
  `git remote set-head origin --auto`, or name the branch with `--param git.branch=main`.

[`commands.md`](reference/commands.md#starting-in-a-repository) has all arguments and rules of `init`.

## 8. When repositories differ

Your repositories will not all need the same rules. Take the first of these that fits:

| What differs | Where it goes |
|---|---|
| a value, such as the name of the repository or of its main branch | `params` in the manifest |
| a rule that only one repository needs | the text of that repository, in its `CLAUDE.md` or `AGENTS.md`, outside of what Bahamas writes |
| a rule for one kind of repository, such as those that are deployed | a [profile](reference/process-source.md#profiles). The process marks the rule with a tag, and the profile sets the tag |
| an addition that several repositories share, but not all | an [overlay](reference/overlays.md), a directory beside the process |

- A repository chooses with `profile = "service"` and, under `[source]`, `overlays = ["overlays/security"]` in its
  manifest, or with `--profile` and `--overlay` when it starts with `init`.
- **As soon as a process has profiles, each repository has to choose one.** So the version that brings the first ones is a new
  major version.
- **An overlay can only add rules or make a number stricter.** It cannot delete or change what the process says. If a rule
  does not fit a repository, change the process, for example with a profile.

After a change in the manifest, run `bahamas sync`. If the change needs `bahamas upgrade`, as one under `[source]` does, it
stops and says so.

## 9. Replace a tool

Suppose you give up GitHub Issues for a tool of your own that has no adapter yet. [Writing an adapter](writing-an-adapter.md)
shows how, with the files of steps 2 and 3. So go back to the first repository, the one with the directories `process` and
`bindings`. Only the binding changes, not the process.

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

[`examples`](https://github.com/tweggen/nassau-studio/tree/main/examples) has a larger process, with bindings, adapters and an overlay.
