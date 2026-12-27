# P1: the compiler

**Status:** Draft, not approved. No Go is written before the owner approves this plan.
**Ticket:** STU-4. **Written against:** `e921f12` of this repository.
**Implements:** phase P1 of [`01-PROCESS-STUDIO.md`](01-PROCESS-STUDIO.md) (§7), called "the design"
below. A bare § means a section of this plan.

---

## 1. What P1 delivers

One binary, `bahamas`, with three commands:

| Command | Does | Exit code |
|---|---|---|
| `sync` | compiles a process source and a binding, and writes the files of the chosen targets | 0 written or already current, 2 error |
| `check` | compiles the same inputs in memory and compares them with the files on disk | 0 equal, 1 different, 2 error |
| `adapter check` | validates one adapter against the contract, without running anything | 0 valid, 1 invalid, 2 error |

Around it: the published formats, a GitHub and a bare adapter, an example process, releases, and
documentation for outside adopters. In `tweggen/nassau-process`: Nassau's process as source, two
bindings, and the Crew and thinktank adapters. In cyber: a `NASSAU-PROCESS.md` that the compiler
wrote.

**Not in P1:** manifest and lock, `--digests-only`, profiles, levels, `upgrade`, `explain`, hooks,
skills and MCP configuration (P2a); overlays, waivers, `init` (P2b); signing (STU-8).

**First ticket:** STU-5, the process baseline. The design (§8) wants it taken before P1 changes
anything.

## 2. What the harnesses really read

Checked on 2026-12-27 against the vendors' documentation, and for Codex against its source. This
settles the point that no review round of the design had verified.

| Harness | Reads | Limits that matter here |
|---|---|---|
| Claude Code | `CLAUDE.md`; `@path` imports, up to four hops; `AGENTS.md` only without a `CLAUDE.md` | strips block-level HTML comments from `CLAUDE.md`; whether also from an imported file is not documented |
| Codex | `AGENTS.md`, one per directory from the project root to the working directory, concatenated | cuts the text off at `project_doc_max_bytes` (default 32 KiB, to be confirmed in step 4); no import syntax; its loader does not strip comments |
| Cursor, desktop ("Agents Window") | `.cursor/rules/*.mdc`; `AGENTS.md` in the root and in subdirectories | a `.md` file in `.cursor/rules` is ignored; an `@file` mention is not inlined; under 500 lines per rule is advice |
| Cursor, terminal | `AGENTS.md`, `CLAUDE.md`, `.grok/rules/*.md` and the files directly in `.cursor/rules` | no subdirectories of `.cursor/rules`; no deduplication documented |

**Cursor is now called Grok Build** (renamed on 2026-11-30 according to secondary sources; its
documentation has moved to `docs.grok.com/build`). The `.cursor/rules/*.mdc` format is still
documented, with no announced end. The third target therefore stays as decided in Q4, but it is
named after the file format and not after the product.

Two consequences:

1. **Targets are a choice per repository, not a set to emit together.** The Cursor terminal reads all
   three, so a repository with all three shows it the same process up to three times. `sync` warns
   when the chosen targets are read by the same harness, and the documentation says which to pick:
   `claude-md` and `agents-md` for most repositories, `cursor-rules` where there is no `AGENTS.md`.
2. **`AGENTS.md` is shared.** It has no import, so the process text and the repository's own text live
   in one file (§6).

## 3. The process source

A directory with a `process.toml` and Markdown files.

```toml
format = 0
name = "example"
version = "1.0.0"
title = "Example process"
output = "EXAMPLE-PROCESS.md"     # file name for the claude-md target
files = ["process.md"]            # concatenated in this order
tags = ["deploys", "has-plans"]   # every tag the source may use

[params."review.min_rounds"]
default = "1"
tightens = "up"                   # read by overlays from P2b on
```

The Markdown stays readable on a code host: directives are HTML comments, and substitution is limited
to placeholders. There are no loops, no expressions and no includes.

**Placeholders** are written `{{name arg=value else "text"}}`; arguments and `else` are optional.

| Name | Becomes |
|---|---|
| `tracker.claim` | the call template of the adapter bound to that capability |
| `tracker.set_state state=review` | the template's variant for that argument value |
| `tracker.name` | the display name of the group's adapter |
| `tracker.set_state.note.merge_guard` | a note about behaviour, or the `else` text, or nothing |
| `tracker.note.fallback` | a note about the whole group |
| `roles.reviewer` | how the binding realises the role for this target |
| `param.review.min_rounds` | a process, binding or repository parameter |
| `ref.lifecycle` | the number of the section with that id, such as `§3` |

`\{{` is a literal `{{`. An unknown name, a missing argument or a missing parameter is an error with
file and line. A value containing a line break is an error where the placeholder shares its line with
other text, so a table row cannot break.

**Blocks** mark a section or any run of lines:

```markdown
## Ticket lifecycle
<!-- bahamas:section id=lifecycle -->

<!-- bahamas:if tags="deploys" -->
1. Before saying a fix is live, compare the deployed revision with the merge commit.
<!-- bahamas:end -->

<!-- bahamas:optional-if-unbound needs="knowledge.brief" -->
Read {{knowledge.brief path="the path in hand"}} first.
<!-- bahamas:end -->
```

- `if` keeps its content when every listed tag is set.
- `optional-if-unbound` drops its content when a capability in it is bound to `unavailable`. A
  capability is in the block if a placeholder names it or `needs` lists it; `needs` is for prose
  that depends on a capability without naming it. Outside such a block, an unavailable capability
  fails the compile.
- `section` gives a heading an id and may carry `tags` and `optional-if-unbound` for the whole
  section, which ends at the next heading of the same or a higher level.

**Numbers are the compiler's job**, because a dropped block would leave gaps and wrong references:
- Headings at level 2 are numbered in the output, and `ref.<id>` follows them. A reference to a
  section that was dropped is an error, unless the reference was dropped with it.
- An ordered list whose items are all written `1.` is numbered. Any other list is left alone.

**Lines are never re-wrapped.** Otherwise a one-word change in a binding would move text across a
paragraph, and the gate "changes only the lines that use it" could not hold.

`git` itself is not a capability. All bindings assume it, so the source may name `git` commands
directly, but no code host's CLI.

## 4. The vocabulary

`vocabulary.toml` is embedded in the binary and is the single definition of the capabilities of the
design's §4: their groups, arguments, permitted argument values and **note keys**. The format
reference is generated from it, so the two cannot disagree.

```toml
[tracker.set_state]
args = { ticket = "text", state = ["in_progress", "review", "done", "blocked"] }
notes = { merge_guard = "What the tracker verifies before it accepts done." }
```

- **Note keys belong to the vocabulary.** A process asks for a note and an adapter from another
  vendor supplies it. They can only meet if the key is defined in one place. Adding a note key is a
  minor change, because a missing note falls back; adding a capability stays a major one (design
  §9a).
- A capability may have **required** arguments. Everything else is optional for the process, and an
  adapter that cannot carry an argument lists it under `drops`.
- `workspace.*` is provided by the built-in `git` adapter.

The vocabulary was compared with every place where Nassau's process names a tool. The capabilities
suffice. What they lacked are notes, at the level of a capability and of a group, and argument values
such as "file this for a human to shape". The comparison itself names Nassau's rules, so it stays out
of this repository; it is on STU-4.

## 5. Adapters and bindings

**An adapter** is a directory with an `adapter.toml`. It is data; nothing in it is executed.

```toml
format = 0
name = "github"
version = "0.1.0"
display = { tracker = "GitHub Issues", codehost = "GitHub", ci = "GitHub Actions" }
params = { repo = "required" }

[capability."tracker.set_state"]
call = "`gh issue edit <n> --add-label <state>`"
drops = []

[[capability."tracker.set_state".variant]]
when = { state = "done" }
call = "`gh issue close <n>`"

[capability."tracker.set_state".notes]
merge_guard = "GitHub does not check the pull request, so confirm the merge first."
```

`adapter check` reports: unknown keys; capabilities or arguments that are not in the vocabulary; an
argument that no template uses and that is not listed under `drops`; a variant for a value that does
not exist; a missing display name; a parameter that is used but not declared, or the reverse. Its
output says that it is a static check and does not prove that a call works.

**A binding** is one file.

```toml
format = 0
name = "bare"

[adapters]
github = "../adapters/github"
bare = "builtin:bare"

[bind]
tracker = "github"                       # the whole group; also supplies tracker.name
knowledge = "bare"
"knowledge.brief" = "unavailable"        # one capability, overrides the group

[params]
"github.repo" = "example/project"

[targets.claude-md.roles]
implementer = "a subagent"
reviewer = "a different subagent, read-only"
```

- A group row names the adapter that supplies the group's display name, and a capability row
  overrides it. This is needed at once: in Nassau's house binding, asking for knowledge and recording
  it go through different adapters.
- A binding with an unknown key, a capability bound twice or an adapter that does not provide what is
  bound to it fails the compile.
- **Target sections are keyed by target, not by harness.** The design says "per harness", which does
  not work for `AGENTS.md`, because many harnesses read the same file.

**What the `agents-md` section says.** It has to be true in every harness that reads the file. So it
never names a model or an agent type, and it describes a role by its independence: the reviewer is
"a fresh session or subagent that did not write the change". If a binding leaves a role out, the
compiler uses this neutral wording for every target. Codex does support subagents with their own
models, but through its own configuration files, which is wiring and so belongs to P2a at the
earliest.

**Bare and GitHub.** The GitHub adapter covers issues, pull requests and CI through `gh`. The bare
adapter covers knowledge through a checked-in `docs/DECISIONS.md`: ask means read it, record means
add an entry, retire means mark an entry as replaced. It cannot provide `knowledge.brief` or
`knowledge.import_document`. `deployment.live_revision` is unavailable in both bindings in P1.

## 6. Targets, `sync` and `check`

```
bahamas sync --process DIR --binding FILE --target claude-md [--target …]
             [--tags deploys,has-plans] [--param key=value …] [--out DIR]
bahamas check   (the same arguments)
```

| Target | Writes | The repository keeps |
|---|---|---|
| `claude-md` | `<output>`, a file it owns completely | `CLAUDE.md`, with an import line `@<output>` |
| `agents-md` | the part of `AGENTS.md` between two marker comments | everything outside the markers |
| `cursor-rules` | `.cursor/rules/<name>.mdc`, with `alwaysApply: true`, directly in that directory | its other rules |

- **`sync` never edits text it does not own.** If `CLAUDE.md` lacks the import line, or an existing
  `AGENTS.md` lacks the markers, it changes nothing in that file, says which lines to add, and exits
  with an error. A missing `AGENTS.md` is created. The lines are added by hand once per repository.
- **`check` covers the same ground.** A missing import line is a difference: the compiled file
  would be correct, and no Claude Code session would load it. An import inside a code span or a code
  block does not count, because Claude Code ignores it there.
- **Writes are all or nothing per run.** Everything is compiled first, then written through a
  temporary file and a rename. An error in one target leaves all files as they were.
- **The size of `AGENTS.md`** is compared with Codex's default limit, counting the whole file.
  Exceeding it is a warning.
- **The header** of each output names the process, its version and the binding, and says not to edit
  the file. It does not name the version of `bahamas`: that would change every output with every
  release. The lock records it from P2a.
- **Output is deterministic:** UTF-8, LF, no timestamps, sorted wherever order is not given. `check`
  treats CRLF on disk as LF, so a Windows checkout does not fail.
- `check` prints a unified diff of the first differences and names the `sync` command that fixes
  them.

## 7. Building and releasing

- **Module** `go.nassau-records.de/bahamas`, at the root of this repository. Go 1.27, pinned in
  `go.mod`. Building does not need the vanity address to resolve, so P1 does not wait for STU-7.
- **Dependencies:** the standard library and one TOML parser. The candidate is `BurntSushi/toml`;
  step 2 confirms its licence and that it reports unknown keys, which the formats rely on. A further
  dependency needs a reason in its PR.
- **CI on every pull request:** `gofmt`, `go vet`, tests on Linux, macOS and Windows, and `sync` plus
  `check` on the example process. It runs with a read-only token, because forks can open pull
  requests. Third-party actions are pinned by commit.
- **Release:** the owner pushes a tag `v0.x.y`. A workflow then builds static binaries for Linux,
  macOS and Windows on amd64 and arm64, writes `SHA256SUMS` and publishes a GitHub **pre-release**
  (design §6.4). It uses a script in this repository instead of a release tool, which would be one
  more supplier in the chain.
- **Builds are reproducible.** A second job builds the same tag on another runner and compares the
  checksums. Until releases are signed, this is what lets anyone verify a binary.

## 8. The example process

`examples/process` describes a small invented team. It is the test fixture and the documentation's
example at once, so an example that stops working fails CI. It uses every feature of §3 at least
once, contains no rule of Nassau's, and compiles under:

- **bare**: the GitHub and bare adapters;
- **files**: a second tracker adapter in `examples/adapters`, which keeps tickets as Markdown files.
  It stands in for an outside vendor's adapter and is what the adapter guide walks through.

## 9. Nassau's process

This part happens in `tweggen/nassau-process` (private), in four steps:

1. **Import `NASSAU-PROCESS.md` unchanged** from a named cyber commit, as its own commit.
2. **Turn it into source**, with the house binding and the Crew and thinktank adapters. The house
   output is compared with the imported text. Every remaining difference is listed in the PR with its
   reason, because this step must not change a rule by accident.
3. **Add the bare binding.** Sections it cannot serve are marked `optional-if-unbound`. The PR lists
   what the bare output loses, for the owner to read.
4. **Check in the compiled output** of both bindings for all three targets, so that a review shows
   what a change does to the text agents read. CI runs `check` on it, and searches the bare output for
   the names of adapters it does not bind. Whether it still describes their *behaviour* is for the
   reviewer, since a search cannot tell.

A gap in the formats found here is fixed in this repository first. That is why the contract stays at
version 0.

**Measurement** (design §4): bytes and words of the source against each compiled output, and tokens if
an API key is at hand. The result goes to thinktank and into the design.

## 10. Cyber

P1's gate closes in cyber, through a CYB ticket that the owner files. The ticket covers:

- `NASSAU-PROCESS.md` replaced by the house compile for `claude-md`.
- **`CLAUDE.md` imports it.** Today it only links to it (`[…](NASSAU-PROCESS.md)`), so a session has
  the process text only if the agent opens the file. The import adds about 10 kB to every session
  there.
- A CI job that runs `check`. It needs two things:
  - the released binary, pinned by version and SHA-256;
  - the source, at a pinned commit of the private `nassau-process`. A workflow's own token cannot
    read another private repository, so this takes a read-only deploy key on `nassau-process`,
    stored as a secret in cyber (question 1).

The pins move into the lock with P2a.

## 11. Steps

Each step is one ticket and one PR, reviewed until GREEN, and starts when the one before it is
merged unless noted. The tickets are filed after approval.

| # | Step | Repository | Done when |
|---|---|---|---|
| 0 | STU-5, process baseline | none | its acceptance criteria are met |
| 1 | Module, CI, `bahamas version` | studio | CI is green on three systems; `CLAUDE.md` has real build and test commands; the required checks can be set on `main` (STU-10) |
| 2 | Vocabulary, source format, compile in memory | studio | every rule of §3 has a test for the accepted and the rejected case; errors carry file and line; compiling twice gives identical bytes |
| 3 | Adapter and binding formats, `adapter check`; the bare, GitHub, `git` and example adapters | studio | all four pass `adapter check`; each defect listed in §5 is found in a broken fixture; changing one capability row, and one group row, of an example binding changes only the lines that use it |
| 4 | Targets, `sync`, `check` | studio | the example compiles under both bindings to all three targets; a hand edit, a missing import line and a missing marker each fail `check`; a failing run writes nothing; the outputs are loaded in Claude Code, Codex and Cursor and the text is seen to arrive, or the harness is named as not verified |
| 5 | Release workflow | studio | a pre-release `v0.1.0` exists for all six platforms; the second build's checksums match; the Linux binary runs `check` in a clean container |
| 6 | Documentation: getting started, format reference, adapter guide | studio | the getting-started commands run in CI; the format reference is generated; a reader without Nassau context has followed the adapter guide (a fresh agent session with only the docs) and its adapter passes `adapter check` |
| 7 | Nassau's source, house binding, Crew and thinktank adapters | process | §9 points 1 and 2; no literal `gh` command in the source |
| 8 | Bare binding, compiled output, CI, measurement | process | §9 points 3 and 4; the measurement is recorded |
| 9 | Adoption in cyber | cyber (CYB) | §10; a hand edit to `NASSAU-PROCESS.md` in a test PR turns CI red |

Step 6 can run beside steps 7 and 8. Step 7 needs step 5, so that `nassau-process` uses a released
binary like any adopter.

**P1's gate** (design §7) and where each part is met:

| Gate | Step |
|---|---|
| cyber's checked-in `NASSAU-PROCESS.md` is compiler output | 9 |
| changing one binding row changes only the lines that use it | 3 on the example, 8 on Nassau's process |
| CI fails on a hand edit | 4, 8, 9 |
| Nassau's process compiles under both bindings to all three targets | 8 |
| the bare output has no trace of an adapter it does not bind | 8 |
| no literal `gh` command in the process source | 7 |

**Size.** The design asks for a new estimate of P1. By steps it is nine tickets after the baseline:
six here, two in `nassau-process`, one in cyber. The largest are 2, 3 and 7. If step 2 or 3 grows past
what one review can cover, it is split at the format boundary, source before vocabulary and adapters
before bindings.

## 12. Changes to the design

This plan's PR also changes `01-PROCESS-STUDIO.md`, in three places:

- §4, Binding: a target section belongs to a target, not to a harness (§5).
- §4, Capability vocabulary: note keys are part of it, and adding one is a minor change (§4).
- §4, Compiled output: Cursor's new name, and that targets are chosen per repository (§2).

## 13. Questions for the owner

1. **May cyber's CI hold a read-only deploy key for `nassau-process`?** Recommended: yes. The key
   opens one repository, for reading only. Without it, cyber cannot run the full check in P1, and a
   hand edit would only be found afterwards by CI in `nassau-process`, which would need a key to
   cyber instead. That would miss the gate "CI fails on a hand edit".
2. **Should cyber import the process file, not just link to it?** Recommended: yes. The rules apply to
   every session, so every session should have them. It costs about 10 kB of context per session.
3. **Do you push the release tags?** Recommended: yes. A release is visible outside and hard to take
   back, like a merge.

## 14. Risks

- **The source becomes a programming language.** §3 has three kinds of block and one kind of
  placeholder. A need beyond that is first answered with plain text in the source.
- **The formats are shaped by one process.** The example with its invented tracker and the bare
  binding are the only counterweight in P1. Version 0 leaves room to correct them.
- **Rewriting changes a rule unnoticed.** §9 point 2 compares the output with the original text.
- **A harness changes what it reads.** Cursor changed its name and added a terminal agent within
  months. Each target is separate, and §2's facts carry a date.
- **An unsigned binary runs in cyber's CI.** It is pinned by SHA-256 and reproducible from the tag;
  signing follows in STU-8.

## 15. Not verified

- Whether Claude Code strips HTML comments from an imported file. If it does not, the header costs
  a few tokens.
- Whether Cursor's desktop app loads `AGENTS.md` and an always-applied rule together, and whether its
  terminal agent follows `@` imports in `CLAUDE.md`.
- Codex's default limit of 32 KiB, which was seen only in a summary of its documentation.

Step 4 tests these where the harness is available.

## 16. Review log

- 2026-12-27: drafted.
