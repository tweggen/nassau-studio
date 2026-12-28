# P2a: manifest and lock

**Status:** proposed, waiting for the owner's approval.
**Ticket:** STU-31. **Written against:** `70f86b6` of this repository.
**Implements:** phase P2a of [`01-PROCESS-STUDIO.md`](01-PROCESS-STUDIO.md) (§7), called "the design" below, in a smaller cut
(§2). A bare § means a section of this plan. "P1" is [`02-P1-COMPILER.md`](02-P1-COMPILER.md).

---

## 1. What P2a delivers

Today a repository's process is pinned by hand: the commit of the source and the arguments of `bahamas check` stand in
a CI file. A developer who wants to compile it has to know both. With P2a a repository says in two files where its
process comes from, and Bahamas does the rest:

| Command | Does |
|---|---|
| `bahamas upgrade` | looks up the newest commit of the source, writes the lock and the compiled files |
| `bahamas sync` | writes the compiled files from the commit in the lock |
| `bahamas check` | compiles from the commit in the lock and compares |
| `bahamas check --digests-only` | compares the files with the digests in the lock; needs no source |

At the end, three more things are true. `nassau-studio` and QBX work on compiled output, cyber's pins have moved from
its CI file into the lock, and the bare binding is in use, which the design's stop gate asks for.

## 2. The cut

The design puts more into P2a. This plan moves three parts out, because each would be built without anyone to use it
or without the facts it needs:

| Part | Goes to | Why |
|---|---|---|
| Hooks, skills, MCP configuration; levels L2 and L3 | a phase of its own, **P2c**, with its own plan | It is as large as the rest together, and its gate in the design cannot be met as written (§9). It depends on P2a and not on P2b |
| Profiles | P2b | Nassau's process has no tagged section, so a profile would choose nothing. The manifest takes `tags` directly |
| `explain` | P2b | It is to show overlays, waivers and dropped arguments. The first two come with P2b |

**Levels.** A repository with a manifest is at L1. The manifest has no field for the level: L2 and L3 are independent
of each other (design §4), so one number could not say "L3 without L2". How they are written down is for P2c.

## 3. The manifest: `.bahamas.toml`

Written by hand, in the root of the repository:

```toml
format = 0
targets = ["claude-md"]
tags = []

[source]
git = "https://github.com/tweggen/nassau-process.git"
ref = "main"
process = "process"
binding = "bindings/house.toml"

[params.github]
repo = "tweggen/cyber"
```

| Key | Meaning |
|---|---|
| `targets`, `tags` | as `--target` and `--tags` today; `tags` is optional |
| `source.git` | the repository with the process, by `https://` or `ssh://` |
| `source.ref` | a branch or a tag that `upgrade` follows |
| `source.process`, `source.binding` | paths in that repository, written with `/` |
| `params.<adapter>` | as `--param`; wins over the binding |

- **An unknown key is an error**, as in all formats.
- **A URL with a password or a token in it is an error.** The file is checked in. The message does not repeat the URL.
- **The manifest and the arguments of P1 do not mix.** With `--process` and `--binding`, `sync` and `check` work as
  today and do not look at a manifest. `nassau-process` needs that for its own output and for trying a change before
  it is committed.
- **A missing parameter is an error already**, if the adapter requires it and the binding leaves it out. Nassau's
  bindings have a placeholder there today, `<owner>/<repo>`, which would hide it. Step 5 removes it.

## 4. The lock: `.bahamas.lock`

Written by Bahamas, checked in, never edited by hand:

```toml
# Written by bahamas. Do not edit; run bahamas upgrade.
format = 0
bahamas = "v0.2.0"

[source]
git = "https://github.com/tweggen/nassau-process.git"
ref = "main"
commit = "a0ff248a3535f14b8a3d6d96fc6b0468498bca1b"

[process]
name = "nassau"
version = "1.0.0"
sha256 = "…"

[binding]
name = "house"
sha256 = "…"

[adapters]
crew = "…"
thinktank = "…"
github = "builtin"

[outputs]
"NASSAU-PROCESS.md" = "…"
```

- **What the digests cover:** the bytes of exactly the files that were read. For `process` these are `process.toml`
  and the files it lists; for an adapter, its `adapter.toml`. Several files are hashed as a sorted list of their paths
  and hashes.
- **An output's digest** is taken after CRLF has become LF, as `check` compares today. For `AGENTS.md` it covers the
  part between the markers, with the markers.
- **Built-in adapters** have no digest. They belong to the version of Bahamas.
- **The version of Bahamas** is information, not a condition. A newer version that gives the same output passes. If
  the output differs, the message names both versions, because that is then the likely reason.
- **The commit and the digests both count.** The commit says where to look. The digest is SHA-256 and does not depend
  on Git's SHA-1.

## 5. Where the source comes from

Bahamas runs the installed `git`. It has the user's credentials, and everyone who has a repository has it. A Git
library in Go would be the largest dependency by far.

1. **In a cache.** `upgrade` fetches into a bare repository under the user's cache directory, one per URL. `sync` and
   `check` fetch only if the commit is not there yet. `check --digests-only` never uses the network.
2. **From a checkout, with `--source DIR`.** `DIR` is a clone that has the commit. Nothing is fetched. This is for CI,
   where the checkout action has the credentials, and for working offline. Uncommitted changes in `DIR` do not count.

In both cases Bahamas reads the files of the locked commit from Git's objects and never checks anything out. So
settings for line ends, filters and `.gitattributes` change nothing, and every machine sees the same bytes.

**A manifest can come from someone else's pull request**, and a developer may run `bahamas` on that branch. Therefore:

- Only the protocols `https` and `ssh` are allowed, also for redirects (`GIT_ALLOW_PROTOCOL`). Git's `ext::` would run
  a command from the URL.
- A URL, ref or path that starts with `-` is an error, and arguments are separated by `--` or `--end-of-options`.
- A path that leaves the source repository, a symbolic link and a submodule are errors.
- `git` runs without asking for a password when there is no terminal.
- As in P1, nothing from the source is executed. It is text, and it ends up in files that a person reviews.

What remains: such a branch can make a developer's `git` contact a server of its author's choice. Opening the branch
in an editor or running its build is the larger risk, so this is accepted.

## 6. Commands

```
bahamas upgrade [--major]        [--source DIR] [--out DIR]
bahamas sync                     [--source DIR] [--out DIR]
bahamas check [--digests-only]   [--source DIR] [--out DIR]
```

`--out` is the root of the repository, by default the current directory, as in P1. Nothing searches upwards for a
manifest.

| Situation | What happens |
|---|---|
| no lock yet | `sync` and `check` exit with 2 and name `bahamas upgrade` |
| the manifest's `git` or `ref` differs from the lock | the same, because the lock belongs to another source |
| other keys of the manifest differ | `sync` compiles with the new values and writes the outputs' digests; `check` finds the difference in the outputs and exits with 1 |
| the files of the commit do not have the digests in the lock | exit code 2: the source is not the one that was reviewed |
| an output was edited by hand | `check` exits with 1 and shows the difference, with and without `--digests-only`; without the source it can only name the file |
| a target was removed from the manifest | `sync` names the file or the part that is left over and exits with 1; it deletes nothing |
| `upgrade` finds a new major version of the process | exit code 1, nothing written; `--major` accepts it |
| `upgrade` finds a newer commit in which none of the files it reads has changed | exit code 0, no file changes; the lock keeps the older commit |

- `upgrade` prints the old and the new version and commit, and which outputs change. The change itself is in the diff
  of the PR.
- **The lock is part of what `sync` writes.** It is replaced last, after the outputs, in the same way that puts
  everything back after an error.
- **`check` also compares the lock** with what it would write, except for the version of Bahamas. An edited lock is a
  difference.
- The import in `CLAUDE.md` and the markers are checked in every form, also with `--digests-only`.

**What `--digests-only` does not find:** a change to a file together with its digest. The full check does. That is why
it has to be asked for, and why §7 has a second check.

## 7. CI

| | Repository can read the source | Public repository |
|---|---|---|
| Who | cyber | `nassau-studio`, QBX |
| Pull request | full check, with the read-only deploy key and `--source` | `--digests-only`, no secret |
| Afterwards | – | full check in `nassau-process`, every night and on demand |

- **The full check** checks out `nassau-process` with its history (`fetch-depth: 0`), so the job needs no commit of
  its own. The lock is the only place with a pin.
- **The nightly job** has a list of public repositories, checks each one out without a credential and runs the full
  check. A difference turns it red in `nassau-process`. The design also wanted a run after each push to a public
  repository. That would need a token there that can start workflows in the private one, which is too much for what it
  brings: the difference is found by the next morning either way.
- This is detection after the merge, as the design accepts for a public repository (§9 there). The outputs contain no
  hooks, and the owner merges every PR.
- **The version and checksum of the `bahamas` binary stay in the workflow.** A program cannot vouch for its own
  download.

## 8. The pilots

**`nassau-studio`, bare binding, `claude-md` and `agents-md`.** Outside contributors and their agents get the bare
compile, with GitHub Issues and a new `docs/DECISIONS.md`. Two things follow:

- `CLAUDE.md` names STU and thinktank today, as the way maintainers work. Those lines move into a section that says it
  is for maintainers.
- **A maintainer's session adds the house process locally**, which the design left open. It needs no new feature: the
  P1 form of `sync` with `--outputs-only --out .bahamas-local` writes the house compile into an ignored directory. The
  maintainer's `CLAUDE.local.md` imports it, with a sentence that it replaces the checked-in process. The session then
  reads both, about 5,000 tokens instead of 2,500. An ignored file is missing in a worktree, so such sessions start in
  the main checkout, as they do now.

**QBX, house binding, `claude-md`.** Its tickets are in YouTrack and its knowledge in thinktank, so the bare compile
would be wrong there. But **QBX is public**, which the design did not know. Checking in the house compile publishes it
(question 1). Its `CLAUDE.md` keeps what belongs to QBX, such as branch names and where worktrees go (`worktree =
".claude/worktrees/"` as a parameter). The sentences that the process now says are removed by hand; `bahamas init`
will help with that in P2b.

**cyber, house binding, `claude-md`.** The arguments and the commit move from `ci.yml` into the manifest and the lock.

QBX and cyber are changed by tickets in their own projects. I write the texts, the owner files them.

## 9. Wiring: what is known for P2c

P2c gets its own plan. This section records what was found while writing this one, and the direction that question 2
asks for.

**The design's gate cannot be met as written.** It wants cyber's hooks to be written by `sync` and verified by
`check`. But `.claude/hooks/` and `.claude/skills/thinktank-extract/` in cyber are the source from which thinktank
publishes its hooks. If Bahamas owned them there, every change to a hook would be a hand edit.

**Proposed division:**

| | Owner |
|---|---|
| What the hooks and the skill contain | thinktank, in cyber, with its version and digest as today |
| Bringing them into a repository that uses them, and `check` there | Bahamas, from the adapter package pinned in the lock |
| The machine: server address, token, `~/.thinker/ide.json`, the user-level install | thinktank's installer |
| cyber itself | keeps its files as their source; Bahamas does not write them |

It fits what exists. The user-level hooks already stand down in a project that wires the same hook itself. Hooks that
are checked in are also there in a worktree and in a fresh clone, where they are missing today. The pilot would be
`nassau-process` instead of cyber: it is private, works with Crew and thinktank, and is not the source of anything
here.

**What P2c has to solve**, from the vendors' documentation on 2026-12-28:

- **Claude Code has no file for hooks that a tool could own alone.** They stand in `.claude/settings.json`, together
  with other settings. A plugin inside the repository would be separate, but it needs a trusted folder, and `claude
  -p` does not give that. Its hooks would be missing in fresh headless clones.
- **An unset variable in `.mcp.json` is passed on as text**, with a warning. Tokens as `${NAME}` keep secrets out of
  the file but need a good error message.
- **Codex skips a new or changed hook until each user has reviewed it**, so every upgrade would ask everyone again.
- Cursor also reads Claude Code's hooks, by default. Writing both would probably run them twice.

**Roles and what reaches a subagent** (STU-25). Answers to its questions, as input for P2c:

- **Where it is declared:** what a role needs, in `[roles]` of the process. What reaches a subagent, in Bahamas, per
  harness and per surface of an adapter (MCP, command line, file), as `yes`, `no` or `unknown`, with the date and
  version of the finding. A binding does not decide it.
- **`unknown` counts as `no`** and gives a warning.
- **A role that cannot be served** fails the compile, unless the process has a text for that case. Nassau's has one
  already: the coordinator gives the subagent its briefing and records its findings. That works in every harness, so
  nothing needs to be built before a process appears for which it is not enough.
- **An output per role** is planned for Claude Code only (`.claude/agents/`). Vibe reads `AGENTS.md` and is not a
  target of its own.
- Documented on 2026-12-28: MCP tools reach a subagent in Claude Code, in Codex and in Cursor's desktop app, except
  for its cloud subagents, and not in Vibe. The test with Vibe's generic subagents is still open, because Vibe is not
  installed on the owner's machine.

## 10. Steps

One ticket and one PR each, reviewed until GREEN, each after the one before it unless noted.

| # | Step | Repository | Done when |
|---|---|---|---|
| 1 | Reading a source from Git: cache, `--source`, the limits of §5 | studio | process, binding and adapters load from a commit; every limit of §5 has a test that fails without it; a clone with CRLF settings, a filter or uncommitted changes gives the same bytes; the tests pass on three systems |
| 2 | Manifest, lock, `upgrade` and `sync` | studio | every key has a test for an accepted and a rejected value; each row of §6 for these commands has a test; an error leaves the lock and the outputs as they were; two runs give the same lock |
| 3 | `check` and `--digests-only` | studio | each row of §6 for `check` has a test; a hand edit of an output and of the lock are found, and a change to both by the full check only; `--digests-only` works without `git` and without a network |
| 4 | Documentation and release `v0.2.0` | studio | "Getting started" goes on to a manifest and its test runs that too; the reference describes both files; the owner has pushed the tag |
| 5 | Bindings without placeholder values; the nightly check | process | both outputs are unchanged; a manifest without `github.repo` fails; the job runs for a list of repositories and turns red for one with a changed file and digest, shown on a branch |
| 6 | `nassau-studio` on the bare compile | studio | the digest check is green in public CI and the full one in `nassau-process`; a hand edit turns the PR red; a fresh session finds the process, and a maintainer's session follows the house process |
| 7 | QBX on the house compile | QBX | the same two checks; the ticket is the owner's to file, after question 1 |
| 8 | cyber: manifest and lock instead of pins in the workflow | cyber (CYB) | the full check is green, and a hand edit turns it red; `ci.yml` names no commit of `nassau-process` |

Steps 6, 7 and 8 do not depend on each other. **P2a's gate** is steps 6 to 8. In addition, one change to the process
has to have gone through `upgrade` into all three repositories, which is also what the design wants before P3.

**Size.** Eight tickets; P1 had nine steps. The largest is step 2. If one review cannot cover it, `upgrade` becomes a
step of its own.

## 11. Changes to the design

In the same PR, in `01-PROCESS-STUDIO.md`:

- §7: P2a is cut down as in §2, P2c is new, `explain` and profiles are in P2b. The Codeberg paragraph gives way to
  what question 3 says.
- §6.1: `explain` belongs to P2b.
- §9: how a maintainer adds the house process (§8), and the nightly check without a run after each push (§7).
- §4: the manifest has no profile and no level in P2a.
- §12: a line in the review log.

## 12. Questions for the owner

1. **May QBX, a public repository, check in the house compile?** Recommended: yes. You have already accepted that the
   bare text is public. The house text adds the names of Crew's and thinktank's tools, most of which QBX's `CLAUDE.md`
   names today, and which models implement and review. It contains no address, no customer and no secret. If you say
   no, another repository becomes the pilot, a private one.
2. **Is the division of the wiring in §9 right?** thinktank owns the content, Bahamas brings it into the repositories
   that use it, the installer looks after the machine, and cyber keeps its own files. Recommended: yes. It decides
   what P2c's plan is about, and nothing is built for it before that plan is approved.
3. **Third binding: not Codeberg, but Forgejo on a server of your own, once you want to move.** Recommended: yes, and
   not in P2a. Codeberg's terms of use forbid projects that "mostly consist of code written by 'generative AI'-tools",
   with Claude named as an example, and allow private repositories only for a few purposes. So neither these
   repositories nor `nassau-process` could go there. Codeberg itself points to Forgejo, the software it runs. An
   adapter for it can be written when the move is planned; the format is the same as for GitHub.
4. **Is pinning by digest enough until the first release outside Nassau?** Recommended: yes, as you decided for P1.
   P2a brings no hooks into any repository, so a tampered source would show up as changed text in a PR. **P2c changes
   that**, because hooks are programs. Signing (STU-8) should be decided with its plan.

## 13. Risks

- **The lock becomes a second place that nobody reads.** Reviewers see digests change and look away. The compiled text
  is in the same diff, and that is what a review has to read.
- **A nightly check can stay red unnoticed.** It runs in a repository with few visitors. GitHub sends a mail for a
  failed scheduled run; whether it reaches the owner is part of step 5.
- **Two processes in one session** in `nassau-studio` (§8). If a maintainer's agent follows the bare text by mistake,
  it files a GitHub issue instead of an STU ticket. Step 6 tests it, and the fallback is a house session that starts
  outside the repository.
- **`git` differs between machines.** Only long-standing commands are used, and step 1 tests on three systems.

## 14. Not verified

- Whether other code hosts let `git` fetch a single commit. GitHub does. Where it fails, Bahamas fetches the branches
  and tags.
- Which version of `git` is the oldest that works. Step 1 finds out and documents it.
- Everything in §9 about harnesses is documentation, not tried.
- Codeberg's terms were read in the Internet Archive's copy of 2026-12-24, because the site did not answer.

## 15. Review log

- 2026-12-28: drafted.
