# P2a: manifest and lock

**Status:** approved by the owner on 2026-12-28, with the recommended answers to all questions of §12. Complete
since 2026-12-29 (§10).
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

At the end, three more things are true. `nassau-studio` and backer work on compiled output, cyber's pins have moved
from its CI file into the lock, and the bare binding is in use, which the design's stop gate asks for.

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
targets = ["claude-md"]
tags = []

[source]
git = "https://github.com/tweggen/nassau-process.git"
ref = "main"
process = "process"
binding = "bindings/house.toml"
commit = "a0ff248a3535f14b8a3d6d96fc6b0468498bca1b"

[params.github]
repo = "tweggen/cyber"

[process]
name = "nassau"
version = "1.0.0"
output = "NASSAU-PROCESS.md"
sha256 = "…"

[binding]
name = "house"
sha256 = "…"

[adapters]
crew = "…"
git = "builtin"
github = "builtin"
thinktank = "…"

[outputs]
"NASSAU-PROCESS.md" = "…"
```

- **The lock repeats the manifest's values.** So a manifest that was changed without `upgrade` or `sync` is found
  without the source, also in public CI. Comments and the order of keys do not count. `targets` and `tags` are
  compared as sets, and no `tags` is the same as an empty list.
- **What the digests cover:** the bytes of exactly the files that were read. For `process` these are `process.toml`
  and the files it lists; for an adapter, its `adapter.toml`. Several files are hashed as a sorted list of their paths
  and hashes.
- **An output's digest** is taken after CRLF has become LF, as `check` compares today. For `AGENTS.md` it covers the
  part between the markers, with the markers.
- **Built-in adapters** have no digest. They belong to the version of Bahamas.
- **The version of Bahamas** is information, not a condition. It is what `bahamas version` prints. `sync` and
  `upgrade` write it only when something else in the lock changes, so developers with different versions do not
  rewrite it in turn. If an output differs, `check` names both versions, because that is then a likely reason.
- **The commit and the digests both count.** The commit says where to look. The digest is SHA-256 and does not depend
  on Git's SHA-1.

## 5. Where the source comes from

Bahamas runs the installed `git`. It has the user's credentials, and everyone who has a repository has it. A Git
library in Go would be the largest dependency by far.

1. **In a cache**, a bare repository under the user's cache directory, one per URL. `upgrade` always asks the server
   for the commit of `ref`. `sync` and `check` use the locked one. A commit is fetched only if it is not there yet.
   [Plan 04](04-LOCKED-COMMIT.md) changes that for `check`, which then also asks the server, and adds `--offline`.
2. **From a checkout, with `sync --source DIR` or `check --source DIR`.** `DIR` is a clone that has the locked commit.
   Nothing is fetched. This is for CI, where the checkout action has the credentials, and for working offline.
   Uncommitted changes in `DIR` do not count, and it does not matter where `DIR` was cloned from, because the digests
   decide. `upgrade` has no `--source`: in a clone it would be unclear which branch is the newest.

In both cases Bahamas reads the files of the locked commit with `git ls-tree` and `git cat-file` and never checks
anything out. So settings for line ends, filters and `.gitattributes` change nothing, and every machine sees the same
bytes.

`ref` is looked up as a tag first and then as a branch. An annotated tag stands for its commit.

**A manifest and a lock can come from someone else's pull request**, and a developer may run `bahamas` on that branch.
Therefore:

- Only the protocols `https` and `ssh` are allowed, also for redirects (`GIT_ALLOW_PROTOCOL`). Git's `ext::` would run
  a command from the URL.
- `commit` has to be a complete object id in lower-case hexadecimal digits, and nothing else that Git would resolve.
  For `ref`, both `refs/tags/<ref>` and `refs/heads/<ref>` have to pass `git check-ref-format`.
- A URL, ref or path that starts with `-` is an error, and a URL stands after `--`.
- No command from `DIR`'s configuration runs. Reading alone does not ensure that: in a partial clone, `git cat-file`
  fetches a missing file, with the program that the configuration names. So a command that only reads may use no
  protocol at all, and a file that the clone lacks is an error.
- Replacement objects (`git replace`) are ignored. That does not make a clone trustworthy: its files can be forged so
  that other text stands under the id of a commit. The digests in the lock find that.
- Of the variables that start with `GIT_`, only those are passed on that say how a user reaches a server or where the
  user's configuration is, such as `GIT_SSH_COMMAND` and `GIT_CONFIG_GLOBAL`. `GIT_DIR` and the like are not.
- A path that leaves the source repository, a symbolic link and a submodule are errors.
- `git` runs without asking for a password when there is no terminal.
- An output, the manifest, the lock or `CLAUDE.md` that leads out of the repository or into `.git` through a symbolic
  link is neither written nor read. A `sync` could otherwise overwrite any file of the developer, and a `check` show it
  in the log of a CI job.
- As in P1, nothing from the source is executed. It is text, and it ends up in files that a person reviews.

What remains: such a branch can make a developer's `git` contact a server of its author's choice, which can also keep
it waiting. Opening the branch in an editor or running its build is the larger risk, so this is accepted.

## 6. Commands

```
bahamas upgrade [--major]                       [--out DIR]
bahamas sync    [--source DIR]                  [--out DIR]
bahamas check   [--source DIR | --digests-only] [--out DIR]
```

`--out` is the root of the repository, by default the current directory, as in P1. Nothing searches upwards for a
manifest.

**Which form is meant.** An argument of P1 other than `--out` (`--process`, `--binding`, `--target`, `--tags`,
`--param`, `--outputs-only`) selects the form of P1, which needs the same arguments as today and ignores a manifest.
Together with `--source` or `--digests-only` it is an error. Without any of them, `.bahamas.toml` is needed; if it is
missing, the message names both forms.

**What each command does**, in this order. "Stops" means that the command ends with exit code 2 and has written
nothing. "1" does not end it: the command goes on, reports what else it finds, and exits with 1 at the end, or with 2
if a later row stops it. There is one exception. When `check` finds the difference in the third row, in either form,
it ends there with 1, because the lock belongs to another source. After the fourth row it goes on with the manifest's
values.

| Situation | `upgrade` | `sync` | `check` | `check --digests-only` |
|---|---|---|---|---|
| The manifest or the lock cannot be read or has an unknown `format` | stops | stops | stops | stops |
| No lock | writes the first one | stops, names `upgrade` | stops, names `upgrade` | stops, names `upgrade` |
| `git`, `ref`, `process` or `binding` differ between manifest and lock | takes the manifest's | stops, names `upgrade` | 1, names `upgrade` | 1, names `upgrade` |
| `targets`, `tags` or `params` differ | takes the manifest's | takes the manifest's | 1, names `sync` | 1, names `sync` |
| The source cannot be read, or does not have the commit | stops | stops | stops, names `--source` and `--digests-only` | not needed |
| The files of the commit do not have the digests in the lock | – | stops | stops | not found |
| The source does not compile | stops | stops | stops | not found |
| An output is missing or was edited | writes it | writes it | 1, shows the difference | 1, names the file |
| The import or the markers are missing | 1, as in P1 | 1, as in P1 | 1 | 1 |
| A file or part from a target that is no longer chosen is still there | 1, names it | 1, names it | 1, names it | 1, names it |
| `[outputs]` does not name exactly the outputs of the chosen targets | writes it | writes it | 1 | 1 |
| Another line of the lock is not what would be written, except `bahamas` | writes it | writes it | 1 | not found |

[Plan 04](04-LOCKED-COMMIT.md) adds to this table: `check` also tests whether `ref` contains the locked commit, and `sync`
and `check` have `--offline`.

- **`upgrade` alone changes `commit` and the digests of the source.** It always takes the newest commit of `ref`, also
  if none of the files it reads has changed; then only that line of the lock is new. It never needs the older commit,
  so it also works after the history of the source was rewritten.
- **A new major version of the process** needs `upgrade --major`. Without it, `upgrade` exits with 1 and writes
  nothing. An older version is accepted and named.
- `upgrade` prints the old and the new version and commit, and which outputs change. The change itself is in the diff
  of the PR.
- **Files that are left over** are recognised by the line that Bahamas writes into every output. Nothing is deleted,
  because only a person knows whether something else refers to it.
- **The lock is written with the outputs:** last, and put back like them after an error. If `AGENTS.md` has no
  markers, it is left alone, as in P1, and the lock gets the digest of the part that belongs there. If a merge left
  conflict marks in the lock, delete the lock and run `upgrade`; the message says so.

**What `--digests-only` does not find:** a lock that was edited, that is another commit, another digest of the source,
or an output that was changed together with its digest. The full check finds all of these. That is why the short form
has to be asked for, and why §7 has a second check.

## 7. CI

| | Repository can read the source | Public repository |
|---|---|---|
| Who | cyber | `nassau-studio`, backer, later QBX |
| Pull request | full check, with the read-only deploy key and `--source` | `--digests-only`, no secret |
| Afterwards | – | full check in `nassau-process`, every night and on demand |

- **The full check** checks out `nassau-process` with its history (`fetch-depth: 0`), so the job needs no commit of
  its own. The lock is the only place with a pin.
- **The nightly job** has a list of public repositories, checks each one out without a credential and runs the full
  check. A difference turns it red in `nassau-process`. The design also wanted a run after each push to a public
  repository. That would need a token there that can start workflows in the private one, which is too much for what it
  brings: the difference is found by the next morning either way.
- This is detection after the merge. The owner accepted that for the bare text in `nassau-studio`. For the house text
  in a public repository the same holds (question 1). In both, the outputs contain no hooks, and the owner merges
  every PR. An edited lock is visible in the diff.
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

**backer, house binding, `claude-md`.** backer has the problem that P2a solves: its `NASSAU-PROCESS.md` is a copy of
cyber's, made by hand on 2026-12-24, with a comment that names the source commit and a checksum. It is out of date
already, and it tells the reader to change the file in cyber, which is wrong since P1. The compile replaces the copy,
`CLAUDE.md` imports it, and the sentence about copying goes. backer is public and has no CI, so the digest check is
its first workflow. Its remarks for the tracker project and for submodules in a worktree stay in its `CLAUDE.md`.

**QBX comes after P2a's gate,** with a ticket of its own. The design had it as the pilot. It is the busiest of these
repositories, it does not have the process text yet, so its `CLAUDE.md` needs a real split, and it belongs to a
family: `nassau-suite` pins it together with the plugin repositories and their common code. A manifest in the
repository `qbx` alone is possible at any time after step 4. What the family needs is for P4 (§11).

**cyber, house binding, `claude-md`.** The arguments and the commit move from `ci.yml` into the manifest and the lock.

backer and cyber are changed by tickets in their own projects. I write the texts, the owner files them.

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
| 1 | Reading a source from Git: cache, `--source`, the limits of §5 | studio | process, binding and adapters load from a commit; every limit of §5 has a test that fails without it; a clone with CRLF settings, a filter or uncommitted changes gives the same bytes; no command from the clone's configuration runs; the fetch is tested against a local repository through a setting that only tests have; the tests pass on three systems |
| 2 | Manifest, lock, `upgrade` and `sync` | studio | every key has a test for an accepted and a rejected value; each row of §6 for these commands has a test; an error leaves the lock and the outputs as they were; two runs, also with two versions of Bahamas, give the same lock |
| 3 | `check` and `--digests-only` | studio | each row of §6 for `check` has a test; a hand edit of an output and of the lock are found, and a change to both by the full check only; `--digests-only` works without `git` and without a network |
| 4 | Documentation and release `v0.2.0` | studio | "Getting started" goes on to a manifest and its test runs that too; the reference describes both files; the owner has pushed the tag |
| 5 | Bindings without placeholder values; the nightly check | process | both outputs are unchanged; a manifest without `github.repo` fails; the job runs for a list of repositories and turns red for one with a changed file and digest, shown on a branch |
| 6 | `nassau-studio` on the bare compile | studio | the digest check is green in public CI and the full one in `nassau-process`; a hand edit turns the PR red; a fresh session finds the process, and a maintainer's session follows the house process |
| 7 | backer on the house compile instead of its copy | backer (BAK) | the same two checks; the differences between the copy and the compile are listed in the PR; the ticket is the owner's to file |
| 8 | cyber: manifest and lock instead of pins in the workflow | cyber (CYB) | the full check is green, and a hand edit turns it red; `ci.yml` names no commit of `nassau-process` |

Steps 6, 7 and 8 do not depend on each other. **P2a's gate** is steps 6 to 8. In addition, one new version of the
process, at least a minor one, has to have gone through `upgrade` into all three repositories. The design wants the
same before P3.

**The gate was met on 2026-12-29** (STU-42). Version 1.1.0 of the process went through `bahamas upgrade` into
`nassau-studio`, backer and cyber, one PR each, and the full `check` of `v0.3.0` is green for all three. The nightly job
in `nassau-process` checks `nassau-studio` and backer, cyber's own CI checks cyber.

**Size.** Eight tickets; P1 had nine steps. The largest is step 2. If one review cannot cover it, `upgrade` becomes a
step of its own.

## 11. Changes to the design

In the same PR, in `01-PROCESS-STUDIO.md`:

- §7: P2a is cut down as in §2, P2c is new, `explain` and profiles are in P2b. The Codeberg paragraph gives way to
  what question 3 says.
- §6.1: `explain` belongs to P2b.
- §9: how a maintainer adds the house process (§8), the nightly check without a run after each push (§7), and that
  public repositories may have the house compile.
- §4: the manifest has no profile and no level in P2a, and parameters stand under the name of their adapter.
- §7: backer is the pilot next to cyber, in P2a's gate and in the stop gate. P4's case is `nassau-suite` with its
  parts. It is larger than "cyber and QBX", and its parts exist twice, as clones and as submodules.
- §7 and §11: P2b's gate names "a repository" instead of QBX, and the stop gate before P3 counts a new version that
  came through `upgrade`.
- §12: a line in the review log.

## 12. Questions for the owner

1. **May a public repository check in the house compile?** Answered with yes by the owner on 2026-12-28, for QBX.
   backer has published a copy of the same text since 2026-12-24.
   - What is public with it: the names of Crew's and thinktank's tools; which models implement and review; the tracker
     key CYB with one ticket number; and the name of one stage of that workflow. There is no address, no customer and
     no secret in it.
   - What goes with it: pull requests there are checked with `--digests-only`, so an edited lock is found the next
     morning and not before the merge.
   - **What is left to decide: backer in place of QBX** as P2a's pilot and in the stop gate before P3. Recommended:
     yes, for the reasons in §8.
2. **Is the division of the wiring in §9 right?** thinktank owns the content, Bahamas brings it into the repositories
   that use it, the installer looks after the machine, and cyber keeps its own files. Recommended: yes. The price is
   that no `check` watches cyber's own hooks, as today. The answer decides what P2c's plan is about, and nothing is
   built for it before that plan is approved.
3. **Does the third binding wait until you plan the move to OpenCommit?** Recommended: yes, so it is not in P2a. You
   named OpenCommit in place of Codeberg on 2026-12-28, and its rules fit: it does "not prohibit projects from making
   use of AI generated code", and private repositories cost 10 euros a month for ten. Codeberg's terms forbid projects
   that "mostly consist of code written by 'generative AI'-tools".
   - The adapter would be one for Forgejo, the software of both hosts, so it does not depend on this choice.
   - To settle before a move: a subscription is only for legal entities, which by the price page includes sole
     proprietors, and a public repository is free only with an open-source licence, which QBX does not have.
   - Not known yet: how much CI OpenCommit offers. Its pages on runners and limits are still empty.
   - What speaks against waiting: until then nothing tests whether the capabilities for code host and CI fit anything
     but GitHub.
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
- **`git` differs between machines.** Only long-standing commands are used, and step 1 was tested on three systems.
  Since then CI tests on Linux and Windows only (STU-40).

## 14. Not verified

- Whether other code hosts let `git` fetch a single commit. GitHub does. Where it fails, Bahamas fetches the branches
  and tags.
- Which version of `git` is the oldest that works. Step 1 finds out and documents it.
- Everything in §9 about harnesses is documentation, not tried.
- Codeberg's terms were read in the Internet Archive's copy of 2026-12-24, because the site did not answer.
  OpenCommit's were read on its own site on 2026-12-28.
- Whether OpenCommit runs CI jobs itself or needs a runner of one's own.
- The oldest `git` that works. By its options it is 2.29, of 2020. The cache is only for repositories with SHA-1 ids.

## 15. Review log

- 2026-12-28: drafted.
- 2026-12-28: Fable round 1: NOT GREEN, 8 required changes. All applied: the lock repeats the manifest's values, §6
  has a table for each command and situation, `upgrade` has no `--source`, `commit` and `ref` are limited, question 1
  names what speaks against it, and the design agrees with the plan again.
- 2026-12-28: Fable round 2: NOT GREEN, 2 required changes: when a finding ends a command, and how `ref` is checked.
  Both applied, with the four optional points. OpenCommit took the place of Codeberg (owner).
- 2026-12-28: Fable round 3: GREEN. One optional point applied: what OpenCommit requires for private and for free
  repositories.
- 2026-12-28: after the GREEN round, from the owner's answer to question 1: backer takes the place of QBX as the pilot
  (§7, §8, §10, §12). Not reviewed again.
- 2026-12-28: step 1 (STU-32) corrected §5: a partial clone does run a command from its configuration, unless every
  protocol is forbidden, and only the digests show that a clone is genuine. Its review: NOT GREEN with 3 required
  changes, then GREEN.
- 2026-12-28: [`04-LOCKED-COMMIT.md`](04-LOCKED-COMMIT.md) (STU-43) replaces parts of §5 and §6: `check` also tests whether
  `ref` contains the locked commit, and `sync` and `check` have `--offline`.
- 2026-12-29: complete; the status and the note on the gate (§10) are new. Not reviewed again.
