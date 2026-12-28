# P1: the compiler

**Status:** complete on 2026-12-28. Approved by the owner on 2026-12-27, after Fable review GREEN, and built in the
steps of §11. What comes next is in the [P2a plan](03-P2A-MANIFEST.md).
**Ticket:** STU-4. **Written against:** `e921f12` of this repository.
**Implements:** phase P1 of [`01-PROCESS-STUDIO.md`](01-PROCESS-STUDIO.md) (§7), called "the design"
below. A bare § means a section of this plan.

---

## 1. What P1 delivers

One binary, `bahamas`, with three commands:

| Command | Does | Exit code |
|---|---|---|
| `sync` | compiles a process source and a binding, and writes the files of the chosen targets | 0 written or already current, 1 written but a line has to be added by hand (§6), 2 error |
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
| Codex | `AGENTS.md`, one per directory from the project root to the working directory, concatenated | cuts the text off at `project_doc_max_bytes` (32 KiB by default, for all files together); no import syntax; its loader does not strip comments |
| Cursor, desktop ("Agents Window") | `.cursor/rules/*.mdc`; `AGENTS.md` in the root and in subdirectories | a `.md` file in `.cursor/rules` is ignored; an `@file` mention is not inlined; under 500 lines per rule is advice |
| Cursor, terminal | `AGENTS.md`, `CLAUDE.md`, `.grok/rules/*.md` and the files directly in `.cursor/rules` | no subdirectories of `.cursor/rules`; no deduplication documented |

**Cursor is now called Grok Build** (renamed on 2026-11-30 according to secondary sources; its
documentation has moved to `docs.grok.com/build`). The `.cursor/rules/*.mdc` format is still
documented, with no announced end. The third target therefore stays as decided in Q4, but it is
named after the file format and not after the product.

Two consequences:

1. **Targets are a choice per repository, not a set to emit together.** The Cursor terminal reads
   `AGENTS.md` and `.cursor/rules`, so a repository with both shows it the same process twice, and
   `sync` warns about that pair. The documentation recommends `claude-md` and `agents-md` for most
   repositories, and `cursor-rules` where there is no `AGENTS.md`. Whether the recommended pair is
   also read twice there depends on whether that terminal follows the import in `CLAUDE.md`, which
   is not documented; step 4 tests it.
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
files = ["process.md"]            # joined in this order, with a blank line between them
tags = ["deploys", "has-plans"]   # every tag the source may use

[roles]                           # wording that is true in any harness
reviewer = "a fresh session or subagent that did not write the change"

[params."review.min_rounds"]
value = "1"
tightens = "up"                   # read by overlays from P2b on
```

The Markdown stays readable on a code host: directives are HTML comments, and substitution is limited
to placeholders. There are no loops, no expressions and no includes. `git` is not a capability. All
bindings assume it, so the source may name `git` commands, but no code host's CLI.

### 3.1 Placeholders

```
{{name key=value key="quoted value" else "text"}}
```

- It stands on one line. `name` is lower-case words joined by dots. A bare value consists of letters,
  digits and `._/-`; anything else is quoted. Inside quotes, `\"` and `\\` are the only escapes.
- `\{{` is a literal `{{`.
- `else` gives literal text for the case that there is **nothing to substitute** (see "Unavailable"
  below). `else ""` is allowed.
- What replaces a placeholder never contains a line break. Otherwise the source would decide where a
  text stands and the adapter whether it fits there, and changing an adapter could break a compile.

| Name | Becomes |
|---|---|
| `tracker.claim` | the call template of the adapter bound to that capability |
| `tracker.set_state state=review` | the template's variant for that argument value |
| `tracker.name` | the display name of the group's adapter |
| `tracker.set_state.note.merge_guard` | a note about a capability's behaviour; without `else`, nothing if missing |
| `tracker.note.fallback` | a note about the whole group; likewise |
| `roles.reviewer` | the binding's wording for this target, otherwise the process's own |
| `param.review.min_rounds` | the process parameter |
| `ref.lifecycle` | the number of the section with that id, such as `§3` |

An unknown name, a missing required argument and a role without any wording are errors with file and
line.

**Unavailable.** What a placeholder does when the binding says `unavailable`:

| Placeholder | Then |
|---|---|
| a call of an unavailable capability | the `else` text; without `else` its block is dropped (§3.2); outside such a block, an error |
| `<group>.name` when no adapter speaks for the group (§5) | the same |
| a note of an unavailable capability or group | nobody supplies it: the `else` text, or nothing |
| a note whose own text calls an unavailable capability without `else` | the same as a note nobody supplies |

**Process parameters have one source in P1: `process.toml`.** Neither a binding nor the command line
can set them. Otherwise a binding could loosen a rule, which the design (§4) rules out. Overlays
change them from P2b on, and only in the direction `tightens` names. Adapter parameters are a separate
namespace that the source cannot use (§5).

### 3.2 Blocks and sections

```markdown
## Ticket lifecycle
<!-- bahamas:section id=lifecycle tags="has-plans" optional-if-unbound needs="tracker.claim" -->

1. Claim the ticket: {{tracker.claim}}.
<!-- bahamas:if tags="deploys" -->
1. Before saying a fix is live, compare the deployed revision with the merge commit.
<!-- bahamas:end -->
<!-- bahamas:optional-if-unbound needs="knowledge.brief" -->
1. Read {{knowledge.brief path="the path in hand"}} first.
<!-- bahamas:end -->
```

- **`if`** keeps its content when every listed tag is set.
- **`optional-if-unbound`** drops its content when something it depends on is `unavailable`. It depends
  on every call and every group name in it that has no `else`, and on the capabilities in `needs`,
  which is for prose that relies on a capability without calling it. Inner blocks are resolved first,
  so what they dropped does not count.
- **`section`** follows a level 2 heading on the next line and gives it an id. All its other
  attributes are optional and apply to the whole section, up to the next heading of level 1 or 2. On
  any other heading it is an error; a block does the job there.
- `tags` and `needs` are lists separated by commas.
- A directive takes a whole line and may be indented. Blocks may nest, and `end` closes the innermost
  one. An unclosed block or a surplus `end` is an error.

### 3.3 Order of work

The result depends on the order, so it is part of the format:

1. Join the files and convert line ends to LF.
2. Find fenced code: from a line that starts, after indentation, with three or more backticks or
   tildes, to the next line with at least as many of the same. Inside it nothing is a directive, a
   heading or a list item. Elsewhere only lines starting with `#` are headings; the underlined form
   is not recognised.
3. Drop blocks and sections that do not apply, then remove all directive lines with their line ends.
4. Number headings and collect the references.
5. Number lists.
6. Substitute placeholders, everywhere: also in code spans and fenced code.
7. Outside fenced code, reduce every run of blank lines to one.

**Headings.** A level 2 heading with a `section` directive is numbered, as `## 3. Title`. Others keep
their text, so an appendix can stay without a number. `ref.<id>` becomes `§3`. A reference to a dropped
section is an error, unless the reference was dropped too.

**Lists.** An item written `1.` starts a numbered list or continues the one at the same indentation. The
list goes on through blank lines and lines indented further than its marker, and ends at any other
line. So a list written `1.`, `2.`, `3.` stays as it is, a nested list has its own count, and a
continuation line has to be indented. From item 10 on, the marker is one character wider, and the
item's further lines are indented by one more space.

**Substitution.**
- A line that holds only placeholders, all of which became nothing, is removed.
- A placeholder that became nothing within a line takes one space before it along, or, if it is the
  first thing after the indentation, one space after it.
- White space at the end of a changed line is removed.
- A substitution that leaves a bare list marker is an error.
- On a line that starts with `|`, a value containing `|` is an error, because it would add a table
  cell.

**Lines are never re-wrapped.** Otherwise a one-word change in a binding would move text across a
paragraph, and the gate "changes only the lines that use it" could not hold.

## 4. The vocabulary

`vocabulary.toml` is embedded in the binary and is the single definition of the design's
capabilities (§4 there): groups, arguments, permitted values and note keys. The format reference is
generated from it, so the two cannot disagree.

```toml
[tracker]
notes = { fallback = "What to use when the tracker's normal interface fails." }

[tracker.capability.set_state]
args = { ticket = "text", state = ["in_progress", "review", "done", "blocked"] }
required = ["state"]
notes = { merge_guard = "What the tracker verifies before it accepts done." }
```

- **Note keys belong to the vocabulary.** A process asks for a note and an adapter from another vendor
  supplies it. They can only meet if the key is defined in one place. Adding a note key is a minor
  change, because a missing note falls back; adding a capability stays a major one (design §9a).
- **Private note keys** start with `x_` and need no entry. An organisation that writes both the
  process and the adapter can use them without waiting for a release of Bahamas. `adapter check` lists
  them for information, not as defects, so nobody takes them for part of the contract.
- `name` and `note` cannot be names of capabilities.

The vocabulary was compared with every place where Nassau's process names a tool. The capabilities
suffice. What they lacked are notes, on a capability and on a group, and argument values such as "file
this for a human to shape". The comparison itself names Nassau's rules, so it stays out of this
repository; it is recorded with STU-4.

## 5. Adapters and bindings

**An adapter** is a directory with an `adapter.toml`. It is data; nothing in it is executed.

```toml
format = 0
name = "github"
version = "0.1.0"
params = { repo = { required = true } }

[group.tracker]
name = "GitHub Issues"
notes = { fallback = "Use `gh api` if a `gh` subcommand fails." }

[capability."tracker.set_state"]
call = "`gh issue edit {{arg.ticket}} --repo {{param.repo}} --add-label {{arg.state}}`"
drops = []
notes = { merge_guard = "{{tracker.name}} does not check the pull request, so first confirm the merge with {{codehost.merge_state}}." }

[[capability."tracker.set_state".variant]]
when = { state = "done" }
call = "`gh issue close {{arg.ticket}} --repo {{param.repo}}`"
```

What the texts in an adapter may contain:

| Text | May use |
|---|---|
| `name` | `{{param.…}}` |
| `call` | `{{arg.…}}`, `{{param.…}}`, `{{<group>.name}}` |
| a note | the same without `arg`, and calls such as `{{codehost.merge_state}}` |

- **`{{arg.ticket}}`** becomes the value the source gives, or `<ticket>` if it gives none, which
  leaves it to the agent. Only required arguments must be given in the source. Any other text in
  angle brackets is literal and also for the agent.
- **A note can call another capability; a call cannot, and nothing can use a note.** So substitution
  cannot loop. It keeps a tracker's adapter from naming the code host: with another code host, the
  note above changes by itself.
- **`{{param.repo}}`** is this adapter's own parameter. Each parameter is either `required` or has a
  `default`. Its value comes from the binding or from `--param github.repo=…`, which wins; both use the
  name that the binding gives the adapter under `[adapters]`.
- **A variant** applies when all values in its `when` match. Two variants that could match the same
  call are a defect.

`bahamas adapter check DIR` reports: unknown keys; capabilities, arguments, values or note keys that are
not in the vocabulary; an argument that is neither used, nor in a `when`, nor listed under `drops`; a
text that uses what the table does not allow or contains a line break; overlapping variants; a missing
group name; a parameter that is used but not declared, declared but not used, or neither required nor
given a default. Its output says that it is a static
check and does not prove that a call works.

**A binding** is one file.

```toml
format = 0
name = "bare"

[adapters]
github = "../adapters/github"
bare = "builtin:bare"

[bind]
tracker = "github"                       # the group; also supplies tracker.name and its group notes
codehost = "github"
ci = "github"
knowledge = "bare"
"knowledge.brief" = "unavailable"        # one capability, overrides the group
deployment = "unavailable"

[params.github]
repo = "example/project"

[targets.claude-md.roles]
reviewer = "a different subagent, read-only"
```

- **A group row** binds the capabilities that the adapter provides and names the adapter that speaks
  for the group, which means that it supplies `<group>.name` and the group's notes. With only
  capability rows, or with `unavailable` in the group row, nobody speaks for it. **A capability
  row** overrides it. This is needed at once: in Nassau's house binding, asking for knowledge and
  recording it go through different adapters.
- **Unbound is not unavailable.** A capability that the source uses and no row covers is an error that
  names the missing row. `unavailable` is a decision someone wrote down. The word is reserved and
  cannot be an adapter's name.
- **`workspace` needs no row.** The built-in `git` adapter provides it unless a row says otherwise.
- Unknown keys, a parameter no adapter declares, a missing required one and an adapter that does not
  provide a capability bound to it by name fail the compile.
- **Target sections are keyed by target, not by harness.** The design said "per harness", which does
  not work for `AGENTS.md`, because many harnesses read the same file.

**What the `agents-md` section says.** It has to be true in every harness that reads the file, so it
should name no model and no agent type. Normally it is empty, and the process's own `[roles]` wording
applies. That wording is in the source and not in the compiler, because Bahamas ships no process
content. A compiler cannot recognise a model name, so this is a rule for reviewers and the
documentation says so. Codex does support subagents with their own models, but through its own
configuration files, which is wiring and so belongs to P2a at the earliest.

**Bare and GitHub.** The GitHub adapter covers issues, pull requests and CI through `gh`. The bare
adapter covers knowledge through a checked-in `docs/DECISIONS.md`: ask means read it, record means
add an entry, retire means mark an entry as replaced. It does not provide `knowledge.brief` or
`knowledge.import_document`. `deployment.live_revision` is unavailable in both bindings in P1.

## 6. Targets, `sync` and `check`

```
bahamas sync  --process DIR --binding FILE --target NAME [--target NAME …]
              [--tags deploys,has-plans] [--param github.repo=o/r …] [--out DIR] [--outputs-only]
bahamas check (the same arguments)
```

| Target | Writes | The repository keeps |
|---|---|---|
| `claude-md` | `<output>`, a file it owns completely | the root `CLAUDE.md`, with an import `@<output>` |
| `agents-md` | the part of `AGENTS.md` between two markers | everything outside the markers |
| `cursor-rules` | `.cursor/rules/<name>.mdc`, with `alwaysApply: true`, directly in that directory | its other rules |

- **Markers.** `<!-- bahamas:process-begin … -->` and `<!-- bahamas:process-end -->`, each on its
  own line, exactly one pair. With one marker missing, or with more than one pair, `sync` treats the
  file like one without markers and `check` reports a difference. `sync` replaces everything from
  the first to the second, including the attributes of the first one. To adopt it in an existing
  file, someone adds an empty pair where the process should stand. A missing `AGENTS.md` is created
  with the pair.
- **`sync` never edits text it does not own, and says what is left to do.** It writes the files and the
  marked part. If the root `CLAUDE.md` lacks the import or an existing `AGENTS.md` lacks the markers, it
  names the lines to add and exits with 1. The other files are written all the same, so the first run
  in a repository leaves the file that the import needs.
- **`check` covers the same ground.** A missing import is a difference: the compiled file would be
  correct, and no Claude Code session would load it. An import in a code span or a code block does not
  count, because Claude Code ignores it there. Only the root `CLAUDE.md` is looked at, not
  `.claude/CLAUDE.md` or `CLAUDE.local.md`.
- **`--outputs-only`** is for a directory that is not a repository's root, such as a collection of
  compiled output. It skips the import and the warning about overlapping targets.
- **After an error nothing has changed.** Everything is compiled first, then written through temporary
  files and renames.
- **Warnings, which do not change the exit code:** `agents-md` together with `cursor-rules` (§2); an
  `AGENTS.md` larger than Codex's default limit, counting the whole file.
- **The header** of each output names the process, its version and the binding, and says not to edit
  the file. In `AGENTS.md` it is the first marker; in a `.mdc` file it follows the frontmatter. It does
  not name the version of `bahamas`: that would change every output with every release. The lock
  records it from P2a.
- **Output is deterministic:** UTF-8, LF, no timestamps, sorted wherever order is not given. `check`
  treats CRLF on disk as LF, so a Windows checkout does not fail.
- `check` prints a unified diff of the first differences and the `sync` command that fixes them.

## 7. Building and releasing

- **Module** `go.nassau-records.de/bahamas`, at the root of this repository. Go 1.27, the newest
  stable release on 2026-12-27. Building does not need the vanity address to resolve, so P1 does not
  wait for STU-7.
- **Dependencies:** the standard library and one TOML parser, `pelletier/go-toml` (MIT, no dependencies
  of its own). Step 2 chose it over `BurntSushi/toml`, which reports unknown keys without their line.
  A further dependency needs a reason in its PR.
- **CI on every pull request:** `gofmt`, `go vet`, tests on Linux, macOS and Windows, and `sync`
  plus `check` on the example process with `--outputs-only`. Anyone can open a pull request from a
  fork, so the workflow has `permissions: contents: read`, uses no secret, and is triggered by
  `pull_request`, never by `pull_request_target`. Actions are pinned by commit.
- **Release:** the owner pushes a tag `v0.x.y` (question 3), and a ruleset allows nobody else to create
  `v*` tags. A workflow builds static binaries for Linux, macOS and Windows on amd64 and arm64 and
  writes `SHA256SUMS`. It uses a script in this repository instead of a release tool, which would be
  one more supplier in the chain.
- **Builds are reproducible:** an exact `toolchain` line in `go.mod`, `-trimpath`, `CGO_ENABLED=0`. A
  second job builds the same tag on another runner. The publishing job starts only if the checksums
  of both agree; it alone has `contents: write`, and it creates a GitHub **pre-release** (design
  §6.4). Until releases are signed, this is what lets anyone verify a binary.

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
2. **Turn it into source**, with the house binding and the Crew and thinktank adapters, which pass
   `adapter check`. The house output is compared with the imported text. Every remaining difference
   is listed in the PR with its reason, because this step must not change a rule by accident.
3. **Add the bare binding.** Sections it cannot serve are marked `optional-if-unbound`. The PR lists
   what the bare output loses, for the owner to read.
4. **Check in the compiled output** of both bindings for all three targets, one directory per binding,
   made with `--outputs-only`. A review then shows what a change does to the text agents read. CI runs
   `check` on it, and searches the bare output for everything that belongs to the house binding alone:
   adapter names, display names, the prefixes of its tool calls and the values of its parameters, so
   also the tracker's product name. Whether the bare output still describes the *behaviour* of such a
   tool is for the reviewer, since a search cannot tell.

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
    stored as a secret in cyber (question 1). The key can read all of that repository, not just the
    pinned commit. So the check is a job of its own, which uses no action except GitHub's checkout,
    pinned by commit and with `persist-credentials: false`. A pull request that gets no secrets, such
    as one from Dependabot, fails this job instead of passing without a check.
- References from outside, such as "`NASSAU-PROCESS.md` §7" in cyber's `CLAUDE.md`, are compared with
  the compiled numbers. They depend on the binding and the tags now.

The pins move into the lock with P2a.

## 11. Steps

Each step is one ticket and one PR, reviewed until GREEN, and starts when the one before it is
merged unless noted. Steps 1 to 8 are STU-17 to STU-24, in order; the owner files the ticket for step 9
in CYB.

| # | Step | Repository | Done when |
|---|---|---|---|
| 0 | STU-5, process baseline | none | its acceptance criteria are met |
| 1 | Module, CI, `bahamas version` | studio | CI is green on three systems; `CLAUDE.md` has real build and test commands; the required checks can be set on `main` (STU-10) |
| 2 | Vocabulary, source format, compile in memory; adapters are stubs behind an interface | studio | every rule of §3 has a test for the accepted and the rejected case; errors carry file and line; compiling twice gives identical bytes |
| 3 | Adapter and binding formats, `adapter check`; the bare, GitHub, `git` and example adapters; the example process (§8) | studio | all four pass `adapter check`; each defect listed in §5 is found in a broken fixture; the example uses every feature of §3, which a test verifies; pointing one capability row, and one group row, of an example binding at another adapter changes only the lines that use it |
| 4 | Targets, `sync`, `check` | studio | the example compiles under both bindings to all three targets; a hand edit, a missing import and a missing marker each fail `check`; a run that ends in an error changes nothing; a first run in a repository without the import writes the files, names the missing line and exits with 1; the outputs are loaded in Claude Code, Codex and Cursor and the text is seen to arrive, or the harness is named as not verified |
| 5 | Release workflow | studio | a pre-release `v0.1.0` exists for all six platforms; a test run with a deliberate mismatch publishes nothing; the tag ruleset is on (owner); the Linux binary runs `check` in a clean container |
| 6 | Documentation: getting started, format reference, adapter guide | studio | the getting-started commands run in CI; the format reference is generated; a reader without Nassau context has followed the adapter guide (a fresh agent session with only the docs) and its adapter passes `adapter check` |
| 7 | Nassau's source, house binding, Crew and thinktank adapters | process | §9 points 1 and 2; both adapters pass `adapter check`; no literal `gh` command in the source |
| 8 | Bare binding, compiled output, CI, measurement | process | §9 points 3 and 4; pointing one binding row at another adapter changes only the lines that use it; the measurement is recorded |
| 9 | Adoption in cyber | cyber (CYB) | §10; a hand edit to `NASSAU-PROCESS.md` in a test PR turns CI red |

Step 6 can run beside steps 7 and 8. Step 7 needs step 5, so that `nassau-process` uses a released
binary like any adopter.

**Left to the steps.** The last review round found these details open and none of them a reason to wait.
Each gets a sentence in the format reference and a test. Those of step 2 are settled in
[`docs/reference/process-source.md`](../reference/process-source.md), those of step 3 in
[`adapters.md`](../reference/adapters.md) and [`bindings.md`](../reference/bindings.md) beside it.

- **Step 2:** blanks inside `{{ }}`; whether `else` text must be quoted; whether a heading needs a space
  after `#` and may be indented; text after a closing fence; whether fenced code at or left of a list
  marker ends the list; item 10's extra space for nested lists and code inside the item; which check
  rejects a line break in a role wording or a parameter value.
- **Step 3:** `\{{` and `else` inside adapter texts; arguments of a call inside a note; an adapter text
  that uses the name of a group nobody speaks for; a note of an unbound capability; a warning when a
  block is dropped because a group has only capability rows.
- **Step 6:** the first `sync` in a fresh repository exits with 1, which the CI run of the
  getting-started commands has to expect.
- **Step 7:** the comparison with the original ignores line wrapping, because an adapter's note is one
  line where the original has a wrapped sentence.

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

This plan's PR also changes `01-PROCESS-STUDIO.md`, all in its §4 apart from a line in its review log:

- Binding: a target section belongs to a target, not to a harness (§5).
- Binding: an unavailable capability does not fail the compile where the source gives a fallback text
  for that one call (§3.1).
- Capability vocabulary: note keys are part of it, adding one is a minor change, and private `x_` keys
  stand outside it (§4).
- Capability vocabulary: the process itself supplies a role wording that is true in any harness (§3).
- Compiled output: Cursor's new name, and that targets are chosen per repository (§2).

## 13. Questions for the owner

All three were answered with yes on 2026-12-27.

1. **May cyber's CI hold a read-only deploy key for `nassau-process`?** Recommended: yes. The key
   opens one repository, for reading only. Without it, cyber cannot run the full check in P1, and a
   hand edit would only be found afterwards by CI in `nassau-process`, which would need a key to
   cyber instead. That would miss the gate "CI fails on a hand edit".
2. **Should cyber import the process file, not just link to it?** Recommended: yes. The rules apply to
   every session, so every session should have them. It costs about 10 kB of context per session.
3. **Do you push the release tags?** Recommended: yes. A release is visible outside and hard to take
   back, like a merge.

## 14. Risks

- **The source becomes a programming language.** §3 has two kinds of block, sections, and one kind of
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
- Whether the text arrives in Codex and Cursor. Neither was installed where step 4 was built.

Settled in step 4, with Claude Code 2.1.358: the text arrives through an import, on its own line or in a
sentence; an import in a code span or a comment is not followed; `AGENTS.md` is read when there is no
`CLAUDE.md`. In Claude Code's own scratch directory no `CLAUDE.md` is loaded, so test elsewhere.

Settled in step 5: the tag ruleset is on, and GitHub reported the owner's tag `v0.1.0` as a bypass of it.

Settled in step 9: a hand edit in a test PR turned cyber's CI red. GitHub's documentation, read on 2026-12-28, says that a
pull request from Dependabot gets no Actions secrets, so it fails the check, as intended. No such PR has been seen yet.

## 16. Review log

- 2026-12-27: drafted.
- 2026-12-27: Fable round 1: NOT GREEN, 13 required changes and 10 nits. The reviewer wrote passages of
  Nassau's process in the format and found the rules for substitution, numbering, unavailable
  capabilities and parameters incomplete. All 13 applied: §3 to §6 are largely rewritten, and the
  gates in §11 and the security of §7 and §10 are tightened. Not followed: the note that Codex leaves
  out whole files at its limit; its source cuts the file that crosses the limit.
- 2026-12-27: Fable round 2: NOT GREEN, 4 required changes and 6 nits for this plan. The reviewer built
  a throwaway prototype from §3 to §5 alone and compiled the example and three passages of Nassau's
  process under two bindings. All four and all six applied. Notes are now always one line, which
  removes a class of cases instead of specifying it.
- 2026-12-27: Fable round 3: GREEN. The prototype was updated and compiled everything again; `sync`,
  `check` and the targets were read, not prototyped. The details it left to the building steps are
  listed in §11.
- 2026-12-27: approved by the owner (PR #4), with yes to the three questions of §13.
- 2026-12-28: complete. Every gate of §11 is met; the last one closed in cyber.
