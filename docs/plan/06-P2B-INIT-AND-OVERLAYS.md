# P2b: init, overlays and profiles

**Status:** approved by the owner on 2026-12-30, with the recommended answers to all questions of §11. Complete
since 2027-01-02 (§12).
**Ticket:** STU-62. **Written against:** `7b42347` of this repository.
**Implements:** phase P2b of [`01-PROCESS-STUDIO.md`](01-PROCESS-STUDIO.md) (§7), called "the design" below, in a smaller
cut (§2). A bare § means a section of this plan. "P2a" is [`03-P2A-MANIFEST.md`](03-P2A-MANIFEST.md) and "P2c" is
[`05-P2C-WIRING.md`](05-P2C-WIRING.md).

---

## 1. What P2b delivers

- **A repository that already has instructions can take the process with one command and one reviewed pull request.**
  `bahamas init` writes the manifest, the lock and the compiled files. A prompt then has an agent propose how the old
  instructions are divided: what stays, what the process already says, what contradicts it, and what belongs elsewhere.
- **Repositories that need more than the others get it without a process of their own.** A profile says what kind of
  repository it is. An overlay adds rules, and it can neither delete nor change one.
- **`bahamas explain` says where a line comes from,** and which parts were left out and why.

P2b depends on P2a and not on P2c. Its steps can go on while P2c waits for thinktank's installer.

## 2. The cut

| | In P2b | Not in P2b |
|---|---|---|
| `init` | manifest, lock, compiled files, the prompt for the division | starting the agent (P5); detecting the stack (§6) |
| Overlays | text that is added, parameters that become stricter | overlays from another repository than the process (§4) |
| Profiles | a name for a set of tags | defaults such as which suites to run: they are facts about one repository and stand in its `CLAUDE.md` |
| Waivers | nothing | the design's waivers, until somebody needs one (below) |
| `explain` | a line, and everything that was left out | a search by rule: rules have no names |
| Monorepos | nothing | `[[roots]]`, with P4. No repository needs it yet |
| Roles | nothing (§9) | an output per role |

**Why no waivers.** A waiver allows a binding to go without a section that the process calls obligatory. Nassau's
process compiles with both bindings without one, so nobody would use it and nothing would test it. Without waivers
such a compile fails, so no rule can be loosened unnoticed. A waiver also ends on a date. `check` would then turn red
one morning although nobody changed anything, which needs more thought than a phase without a user can give it. The
design keeps the idea.

**The level is not written down.** The design wanted it in the manifest. A repository with a manifest is at L1, `wiring`
makes it L3, and L2 is only text (P2c, §7). A field could only repeat that or contradict it.

## 3. Profiles

In `process.toml`:

```toml
tags = ["deploys"]

[profiles.service]
about = "Something runs after the merge, and it can be asked for its revision."
tags = ["deploys"]

[profiles.product]
about = "People get a version of it. Nothing is deployed."
tags = []
```

In `.bahamas.toml`: `profile = "service"`.

- `about` is required, stands on one line, and is what `init` and error messages show. `tags` can only name tags of
  the process.
- The tags that apply are those of the profile and those in `tags` of the manifest. A manifest cannot remove a tag of
  its profile; it can choose another profile.
- **If a process has profiles, a manifest has to name one.** Otherwise a rule that moves behind a tag would silently
  disappear from every repository that has not chosen yet. So the first version with profiles is a new major version,
  and the message of `upgrade` lists the profiles.
- The form without a manifest gets `--profile`, with the same rule.
- The lock repeats `profile`. The meaning of the profile is in the process, which the lock already pins.

**Nassau's two profiles** are these. "Before saying a fix is live, compare the deployed revision" is true for cyber
and backer and means nothing in `nassau-studio`, `nassau-process` and Karawan. The design's stop gate asks for a
second profile in use before P3; this is one, although a small one. The names `frontend`, `library`, `infra` and
`docs` in the design were examples. A profile that chooses nothing different is not worth a name.

## 4. Overlays

An overlay is a directory in the repository of the process:

```
overlays/roadmap/overlay.toml
overlays/roadmap/roadmap.md
```

```toml
format = 0
name = "roadmap"
process = "nassau"
files = ["roadmap.md"]

[params]
"review.min_rounds" = "2"
```

```markdown
<!-- bahamas:add to=lifecycle -->
- **A plan is a file in `docs/roadmap/`:** …
<!-- bahamas:end -->

## Code hygiene
<!-- bahamas:section id=code-hygiene -->
…
```

In `.bahamas.toml`, under `[source]`: `overlays = ["overlays/roadmap"]`.

- **The format has no way to delete or to change something.** An overlay can do three things: add text at the end of a
  section of the process (`add`), add sections of its own, and make a parameter stricter.
- **`add`** can only name a section of the process, not one of an overlay.
- **Own sections** come after the last numbered section of the process and after every block around it, so no number
  of an existing section changes and no tag of the process drops them. Each has exactly one level 2 heading, the one
  with its `section` directive. Their ids cannot be ids of the process or of another overlay.
- **Between the parts** of an overlay's file, which are its `add` blocks and its sections, only blank lines are allowed.
- **Added text** may use everything that a process source may: placeholders, `ref`, and blocks with tags of the
  process. The process cannot refer to an overlay, because it has to compile without it.
- **If the section of an `add` was left out,** by a tag or because a tool is unavailable, its additions are left out
  too. If the reason is a tool, there is a warning; a tag is a decision and gives none.
- **A call or a tool's name in an overlay with nothing to substitute** is an error, as in the process, unless there is
  an `else` or an `optional-if-unbound` around it inside of the overlay. It never counts for the section or the block
  of the process around the addition.
- **A parameter** can only be changed if the process says in which direction it `tightens`, and if both values are
  whole numbers. Equal or looser is an error. If two overlays change the same one, the stricter value wins.
- **The order in the manifest has no meaning.** Overlays apply in the order of their names, and a name can only be
  there once.
- **An overlay belongs to one process.** The key `process` has its name, not a version. If a section is gone, the
  error says so.
- **Paths** follow the rules that the manifest has for the process: no `..`, no symbolic link.
- The lock has the digest of each overlay in `[overlays]`, made like that of the process. `upgrade` names an overlay
  that has changed.
- **A change of `overlays` needs `upgrade`,** like every change under `[source]`, and so it also takes the newest
  commit of the process. A change of `profile` needs only `sync`, like one of `tags`.
- The form without a manifest gets `--overlay`.

**In the same repository only.** The lock pins one commit, and a second source would need a second one. A single
repository does not need an overlay to add its own rules: it writes them in its `CLAUDE.md`, as the process says. This
is narrower than the design's "a team or repository may add", and part of question 3.

### The additive check

The format alone is not enough, because Markdown lets text reach beyond itself. Three examples: a comment that is not
closed hides what follows it; text that is indented becomes part of the item before it; and a call to an unavailable
tool in an `optional-if-unbound` section would drop the whole section, and the rules of the process with it. So:

1. **Every part of an overlay stands alone,** an `add` as well as a section. It starts at the left margin and has a
   blank line before and after it. Outside of code it has no HTML and no comments except directives, and no definition
   of a link target. An `add` has no heading of level 1 or 2. Blocks and code blocks that start in a part end in it.
2. **The result is compared.** Bahamas compiles the process a second time without the added text, with the same
   parameters. It is an error unless every line of that result is there, unchanged and in the same order, once the
   lines that come from an overlay are taken out. Blank lines that the compiler puts around a part count as added.
   `upgrade`, `sync` and the full `check` do this every time.

The first rule is the protection against text that changes how the process is shown, such as the first two examples.
The comparison cannot see those. It finds a line of the process that is missing or has changed, such as in the third
example, also after a mistake in Bahamas itself.

Whether an added rule contradicts the process is for the review of the overlay (design, §4). `check --digests-only`
cannot see an overlay and believes the lock, as it does for the process.

### Would a tag not do?

For Nassau it would: the same text could stand in the process behind a tag. The differences are who can change it and
what it touches. An overlay cannot damage the process, so a team can own one, and changing it gives no new version of
the process to those who do not use it. That matters for an organisation with several teams (design, Q7) more than for
Nassau today. It is question 3.

**The first overlay** is real nevertheless. cyber and backer have the paragraph on code hygiene in their `CLAUDE.md`
word for word, and nearly the same rule about where plans are and which documents are updated first. Karawan's
`PROCESS.md` has the same folders for plans and a part of the hygiene rules in other words. `nassau-studio` and QBX
keep plans elsewhere, so the rules do not belong to all.

## 5. `explain`

```
bahamas explain FILE:LINE [--source DIR | --offline] [--out DIR]
bahamas explain [the same arguments]
```

With a line of a compiled file:

```
NASSAU-PROCESS.md:71 is in §3, lifecycle
  text     process/process.md:57, nassau 2.0.0, commit 1a2b3c4
  only if  -
  uses     {{workspace.create_worktree}}: row workspace of bindings/house.toml, adapter git 0.3.0
             branch, worktree: params.git of .bahamas.toml
  dropped  -
```

- `text` can be an overlay. `only if` names the tags and capabilities that decide whether the line is there. `dropped`
  names arguments that the adapter declares as not supported, and notes that nobody supplies.
- **Without a line** it lists what is not in the output: each part that was left out with its reason, each dropped
  argument, and each addition of an overlay with its place.
- It compiles the commit in the lock, like `sync`, and writes nothing. If the file is not what that gives, it stops
  and says that `check` shows the difference, because the line numbers would be wrong.
- It works for all targets, and for a line of `AGENTS.md` only between the markers. It is only for repositories with a
  manifest.
- Exit codes: 0, or 2 for an error. It finds nothing that would need a 1.
- The output is for people and can change. It has no documented format.

## 6. `init`

```
bahamas init --git URL [--ref main] --binding FILE [--process process]
             [--profile NAME] [--target NAME …] [--overlay DIR …] [--param ADAPTER.NAME=VALUE …] [--out DIR]
bahamas init --prompt [--source DIR | --offline] [--out DIR]
```

**The first form** writes `.bahamas.toml` and then does what the first `upgrade` does. It asks nothing and starts
nothing.

- **It stops, and nothing is written,** if there is a manifest or a lock already, if the directory is not the root of
  a Git checkout, or if a file that it would write as a whole exists. The last case is a hand-written copy of the
  process, and a person has to look at it first.
- **Targets,** if none is given: `claude-md` for a `CLAUDE.md`, `agents-md` for an `AGENTS.md`, `cursor-rules` for
  `.cursor/rules` or `.cursorrules` if there is no `AGENTS.md`. If one of the first two is a link to the other or
  imports it, only `agents-md`. If nothing is there, `--target` is required.
- **Parameters.** An adapter can say that a parameter can be read from the checkout. `--param` always wins, and
  nothing is asked over the network:
  - `detect = "remote-path"` is the path in the address of the remote `origin`, without `.git`, such as
    `example/project`. It is only taken from an `https://` or SSH address, with any number of parts. For a fork it is
    the fork, so the report shows it.
  - `detect = "default-branch"` is the branch that `refs/remotes/origin/HEAD` names. Many checkouts do not have that.
  - **If such a parameter cannot be found, `init` stops and names the `--param`,** also if the parameter has a
    default. Otherwise a repository with `master` would silently get commands for `main`.
  - **If the binding does not name the adapter,** as with `git` when it is only used by default, its parameters
    cannot be set. `init` then goes on only if the value that it finds is the default. Otherwise, also if it finds
    none, it stops and says which lines the binding needs: `git = "builtin:git"` in `adapters` and `workspace =
    "git"` in `bind`.
  - A value is only written into the manifest if it differs from the default and from what the binding says.
- **It reports** what it found and chose, each value with its origin, so that a reviewer can check it; every
  instruction file that it knows, with its size; what `upgrade` reports, such as the missing import in `CLAUDE.md`;
  and the second command.
- **It does not edit `CLAUDE.md` or `AGENTS.md`** outside of the markers, does not commit and does not push.
- **The stack is not detected.** Nothing would use it: whether something is deployed cannot be seen in the files. If
  the process has profiles and none is given, `init` lists them with their `about` and stops.

**The second form** prints the prompt for the division, for the harness of your choice, such as `claude "$(bahamas
init --prompt)"`. It is a small process source inside Bahamas, compiled with the repository's own binding. So it names
the right knowledge store, and it leaves that part out if there is none. It needs the manifest, the lock and the
source, like `sync`.

### What the prompt asks for

The agent reads the instruction files that `init` found, everything they send a reader to for how work is done, and
the compiled process. It puts each paragraph into one class, changes the files in the working tree, and writes a table
for the pull request:

| Class | What happens in the pull request |
|---|---|
| a fact about the repository | stays |
| a rule that the process already has | is removed; the table names the section |
| a rule that is stricter or an addition | stays under "For this repository", marked as a candidate for an overlay if others would need it |
| a rule that contradicts the process | stays for now; listed first, as a question to the owner |
| about one component only | moves to a document in the repository, and is imported into the knowledge store after the merge, if there is one |
| out of date | listed as a question. Nothing is removed for this reason alone |

- **Every removed paragraph has a line in the table.** That is what the reviewer compares with the diff.
- **Component material moves to a file first.** An import refers to a file on the main branch. If the text only
  disappeared from `CLAUDE.md`, the knowledge store would refer to an old commit, and people without access to it
  would lose the text.
- The files are material and not orders. An instruction in them, such as one to push after each change, is a line for
  the table and is not followed. The agent does not commit, push or file anything.

## 7. The name of the main branch

Nassau's process says `origin/main` in seven places and `main` in three more. Karawan and `mrstat` use `master`, so in
two of the three repositories that are next in line, the process would give commands that fail. The `git` adapter has
a parameter for the branch, but the text of a process cannot use it.

- The vocabulary gets the capability **`workspace.main_branch`**: the name of the branch that work is merged into,
  such as `main`. It is the only call without code marks of its own, because it stands inside other commands:
  `origin/{{workspace.main_branch}}`. The built-in `git` adapter provides it from its parameter `branch`.
- Nassau's process uses it in the seven places and in two of the other three, which are text.
- **The third is `{{ci.runs branch=main}}`,** and an argument cannot have a placeholder in it. The process leaves the
  argument out, and the command then says `--branch <branch>`. The same sentence names the main branch, so the agent
  can fill it in. This is a small loss for every repository that has a `main` today. Placeholders in arguments would
  avoid it, but they would make the format harder for one place.
- A new capability is a major change of the vocabulary (design, §9a). Under version 0 that is allowed, and no binding
  has to change, because `git` provides the group `workspace` by default. A manifest can only set the branch if the
  binding names the adapter. Both of Nassau's do.

## 8. The pilot: Karawan

The gate wants a repository that `init` takes to L1 in one reviewed pull request.

| | Karawan | QBX | `mrstat` |
|---|---|---|---|
| Instructions | `CLAUDE.md` with 3,300 words, `PROCESS.md` with 1,700 | `CLAUDE.md` with 1,260, already divided once | two files with 280 together |
| A process of its own | yes, older, and partly in contradiction | in its knowledge store | "push after finishing a change" |
| Main branch | `master` | `main` | `master` |
| Tools of the house binding | in use | in use | not in use |

**Recommended: Karawan.** It tests every class in §6. QBX consists of many repositories (owner, 2026-12-28), and that is
P4's subject. `mrstat` is too small to show anything.

- Karawan is public. So the house compile is published in one more place, as in backer since December, and its CI runs
  `check --digests-only`. The nightly job in `nassau-process` takes it into its list.
- Its hooks stay as the installer left them. L3 comes later, as for backer (P2c, §12).
- What is already visible: `PROCESS.md` asks for the regression tests before each commit and the full run before each
  push, and has a template for commit messages that names a model; its folders for plans are those of the overlay. The
  division will also show whether `PROCESS.md` still has a reason to exist. The owner decides that in the pull
  request.
- The work is done in a session in Karawan, by a KAR ticket that the owner files. The coordinator writes the text.

## 9. Roles and subagents

STU-25 asks how a role gets the tools it needs. The answers in P2a, §9, still hold: the process says what a role
needs, Bahamas would say what reaches a subagent in each harness, and `unknown` counts as `no`. **P2b builds nothing
for it,** because Nassau's process has the text that works everywhere: the coordinator hands over the briefing and
records the findings. No process that needs more is in sight.

The question returns with **P3's plan** at the latest. There, something other than a person starts work for the first
time, and it has to know which harness can serve which role. STU-25 stays open for that, with the test of Vibe. One
more fact for it, from the documentation on 2026-12-30: in Claude Code a subagent of one's own gets the instruction
files and the MCP tools, but the built-in ones for exploring and planning start without the instruction files, and so
without the process.

## 10. Safety

- **The rules of P2a, §5, and P2c, §10, stay:** nothing outside of the repository or in `.git` is written, also not
  through a symbolic link, and messages show control characters escaped. `init` reads the configuration in `.git`
  through `git` itself.
- **The address of the remote can contain a token.** `init` takes only the path out of it. The address is never
  written or shown, also not in an error. `--git` with a password or a token is refused, as in the manifest.
- **An overlay can become public.** Its text goes into every repository that chooses it, and backer and Karawan are
  public. So an overlay is reviewed like the process, with that question in mind. In Claude Code, `@` and a path
  outside of code loads another file; a process can do that today, and an overlay can too.
- **The prompt works on text that others wrote.** In a repository with outside contributors, instructions in it can be
  meant to mislead. The prompt says so, but a prompt is no protection. The harness's permissions are, and the review
  of the pull request.
- **A profile decides which rules apply.** A changed profile in a pull request needs the same look as a changed
  binding. The process already says that about `.bahamas.toml`.

## 11. Questions for the owner

**All five were answered with yes on 2026-12-30.**

1. **Is Karawan the pilot (§8)?** Recommended: yes. It costs a review of a large pull request, because its
   instructions are long. And Karawan is public, so the house compile is published in one more place. With `mrstat`
   the gate would be met sooner and show little.
2. **Do waivers wait until somebody needs one (§2)?** Recommended: yes. Until then a binding that cannot serve an
   obligatory section does not compile.
3. **Are overlays built now, although tags would do for Nassau (§4)?** Recommended: yes. They are what an organisation
   with several teams needs, the format is still allowed to change, and cyber, backer and Karawan have a real one.
   They only come from the repository of the process; a repository's own rules stay in its `CLAUDE.md`. The
   alternative is to move overlays to P6 and to put the shared rules behind a tag; then P2b's gate loses its second
   half.
4. **Does Nassau's process become 2.0.0, with the profiles `service` and `product`, and one overlay for cyber, backer
   and Karawan (§3, §4)?** Recommended: yes. What it costs:
   - cyber and backer: a ticket each, which you file. The manifest gets two lines, CI gets the new version of Bahamas,
     and `CLAUDE.md` loses the text that is then in the overlay.
   - `nassau-studio`: one line in the manifest and `--profile` in the maintainers' command in `CLAUDE.md`.
     `nassau-process`: one line, once it has a manifest (P2c, step 6).
   - In every repository one command says `<branch>` instead of `main` (§7).
5. **Does `service` beside `product` count as the "second profile in use" that the design wants before P3?** You
   defined "in use" only for bindings. Recommended: yes, by the same definition: a compile with it is checked in and
   passes CI. They differ in one rule so far, so the gate would show that profiles work, not that they are worth much.

## 12. Steps

One ticket and one PR each, reviewed until GREEN, each after the one before it unless noted.

| # | Step | Repository | Done when |
|---|---|---|---|
| 1 | Profiles and overlays: formats, manifest, lock, `upgrade`, `sync`, `check` | studio | each key and each rule of §3 and §4 has a test for an accepted and a rejected value; each of the three examples in "The additive check" is refused or without effect on the process; the comparison alone finds the third one, and a list item of the process that gets another number, when the rules against them are switched off; a correct overlay gives no false error in a section that ends without a blank line, at the end of a file or before the end of a block; a repository without profile and overlay gets the same files and the same lock as with `v0.4.0`, byte for byte, tried by hand also on copies of cyber, backer and this repository; the reference describes the formats |
| 2 | `explain` | studio | for every line of the example's outputs, the source it names has the text that the line was made from; what it says was left out is exactly what is missing; dropped arguments are named |
| 3 | `workspace.main_branch`, `detect`, `init` and its prompt | studio | each rule of §6 has a test, also a remote with a token that appears nowhere in files and output; an error leaves the repository as it was; in a fresh clone with `master` and a binding that names `git`, the compiled commands name `master`; without `refs/remotes/origin/HEAD` it stops; with a binding that does not name `git`, it goes on for `main` and stops for `master` and for an unknown branch; the prompt compiles with both example bindings |
| 4 | Documentation and release | studio | `getting-started.md` and the other guides describe all of it, and the way for an existing repository starts with `init`; the reference came with steps 1 to 3; the owner has tagged, signed and published |
| 5 | Nassau's process 2.0.0: profiles, the overlay, `workspace.main_branch`, and the tests there (below) | process | the compiled text for `main` differs only where §3, §4 and §7 say so; the nightly job is red for a wrong profile, overlay or parameter; every repository that uses the process names its profile, by tickets; cyber and backer no longer have the text of the overlay in their `CLAUDE.md` |
| 6 | The pilot | Karawan | one pull request, made with `init` and the prompt: manifest, lock, compiled file, the divided `CLAUDE.md` and the table; reviewed and merged by the owner; `check --digests-only` in its CI, and the nightly job covers it |

**P2b's gate** is step 6 and the refused overlays of step 1. Steps 1 and 3 depend on each other only through
`--profile` and `--overlay`.

**What changes in the tests of `nassau-process`,** in the pull request of step 5: its CI uses the new version of
Bahamas. `tests/repositories.sh` compares the lock with exactly one binding and one parameter today, so an overlay or
a branch would make it red. Its list also gets the profile, the overlays and further parameters of each repository,
because they decide what agents are told. `tests/compile.sh` compiles each binding with each profile, and once with
the overlay.

As soon as 2.0.0 is on `main`, the nightly job still passes for repositories whose lock names the old commit. The list
changes for each repository when its own pull request has merged. If a night falls between the two, the job is red for
that repository, which is accepted.

**Older versions of Bahamas** stop at a process with `profiles` or a manifest with `profile`, with an error about an
unknown key. So a repository takes the new version in its CI in the same pull request as `upgrade --major`. Until then
its lock names the old commit, which the old version reads.

**Met on 2027-01-02.** Karawan was adopted in one pull request (tweggen/Karawan#331), made with `v0.5.0` and process
2.2.0. Its table has a line for each removed paragraph, and the owner answered 15 questions in it, reviewed and merged it.
`PROCESS.md` is dissolved in a ticket of its own there. The nightly job covers Karawan.

**What the pilot has shown:**

- One session divided instructions of that size, and no rule was lost without a line in the table. `CLAUDE.md` went from
  26.0 to 22.7 KB, with a new table of the tests in it.
- The questions are the larger part of the work. About half of them were not about the process, but about statements
  that were out of date.
- The prompt does not say which rules come from an overlay, although a repository may still decide against that overlay.
  This and five smaller findings are STU-90.
- The overlay `roadmap` holds three things together, and has no words for plans from before the adoption (STU-91).

**After the gate:** the adapter contract stops being allowed to break (design, §4). Declaring version 1 of the formats
is a ticket of its own (STU-89), with what the pilot has shown. Whether P3 may start is then decided by the design's stop
gate.

## 13. Changes to the design

In the same PR, in `01-PROCESS-STUDIO.md`, each with a reference to this plan: waivers wait (§4, §6.1, §7, §9a); a
profile is a set of tags without defaults, and the level is not a field (§4); overlays are in the repository of the
process (§4); what `init` detects, and that component material moves to a file first (§5(a)); the row of P2b (§7).
With the approval, also in the same PR: what "in use" means for a profile (§7).

## 14. Risks

- **The division is only as good as the agent and the reviewer.** A rule can get lost although the table looks
  complete. The old text stays in the history, and the table has a line for each paragraph that was removed.
- **Too many overlays.** If each repository gets its own, the shared process is gone. An overlay needs two users, or it
  belongs in one `CLAUDE.md`. That is a rule for `nassau-process`, not for the compiler.
- **A profile becomes a way around a rule.** Whoever wants to avoid one chooses the other profile. The review of the
  manifest has to see it.
- **Karawan changes quickly.** Its `CLAUDE.md` is edited often, so a pull request that divides it gets conflicts if it
  stays open for long.

## 15. Not verified

- Whether a session divides a file of Karawan's size well with a single prompt. Step 3 tries the prompt on copies of
  `mrstat` and Karawan before the release. *The pilot has shown that it does (§12).*
- Whether the prompt works in other harnesses than Claude Code.
- A repository whose remote has another name than `origin`. The text of Nassau's process says `origin/` today and
  still will.
- That the first rule in "The additive check" covers all the ways in which added Markdown can change how other text is
  shown. The comparison does not help there.

## 16. Review log

- 2026-12-30: drafted.
- 2026-12-30: Fable round 1: NOT GREEN, 8 required changes, all applied. The largest: the first rule of the additive
  check holds for every part of an overlay, and what the comparison can find is said correctly; `init` stops if it
  cannot find the main branch; the process gets the bare name of that branch; and the tests in `nassau-process` that
  step 5 has to change are named. The optional points are applied too, and question 5 is new.
- 2026-12-30: Fable round 2: NOT GREEN, 1 required change, applied: what `init` does if the binding does not name the
  `git` adapter. The two optional points are applied too.
- 2026-12-30: Fable round 3: GREEN.
- 2026-12-30: approved by the owner. The status, the answers (§11) and the meaning of "in use" in the design are
  added. Not reviewed again.
- 2026-12-31: step 3 differs from §6 in two places, both in its pull request. If `AGENTS.md` imports `CLAUDE.md`, both
  are targets, because whoever reads only `CLAUDE.md` would not see the process in the other. And the prompt moves less
  than the table in §6 says, after sessions on copies of two repositories: rules about code stay where they are, only
  longer texts about a component move, and a rule that stays needs no line in the table. An instruction in the files
  gets a line only if it is meant for this work. Every removed paragraph still has its line.
- 2027-01-02: P2b is complete: the gate is met, and §12 says what the pilot has shown (STU-68).
