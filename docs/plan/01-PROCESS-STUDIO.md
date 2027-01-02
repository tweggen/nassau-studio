# Bahamas — compile, distribute and run an engineering process for agents

**Status:** Fable review GREEN (2026-12-27, STU-3), after the owner's answers to §10 of 2026-12-23
and 2026-12-27 (CYB-526) were applied throughout. The gates of P0, P1
([`02-P1-COMPILER.md`](02-P1-COMPILER.md)) and P2a ([`03-P2A-MANIFEST.md`](03-P2A-MANIFEST.md)) are met.
**Copied from:** `docs/seeds/process-studio/01-PROCESS-STUDIO.md` in the private repository
`tweggen/cyber` at commit `5b70f8d9` (PR #268; tickets CYB-388 and CYB-526). This copy is the
source of truth from here on, and further work is tracked in YouTrack project STU, not CYB.
**Origin:** the cyber repository. There, `NASSAU-PROCESS.md` (CYB-386) collected a process that had
lived in one agent's memory and in conversation. The owner then asked how a process like that is
deployed to new and existing repositories, to multi-repo checkouts and to new projects, and at
the scale of an organisation with 300+ microservices.
**Decided:** this is its own project, not part of cyber (owner, 2026-10-13). The tool's repository
is `nassau-studio` (Q1). The product is called **Bahamas** and its command is `bahamas` (owner,
2026-12-27). Until then its working name was Process Studio, which this file's name and the review
log (§12) still use.

---

## 1. Goal

An organisation writes its engineering process **once**. Every repository then gets a concrete,
project-specific version that its agents can act on. The process changes in versions, rolled out
incrementally, so 300 repositories can be on different levels and versions without anyone editing
them by hand. The steps that need no judgement run on events. The human's view of many agent
sessions becomes a **queue of decisions**, not a set of chat windows.

## 2. Separation of concerns (the requirement everything else follows from)

| Concern | Owned by | Must not know about |
|---|---|---|
| **Process**: how we work | the organisation | which tools implement it |
| **Tools**: tracker, knowledge store, code host, CI | their vendors (thinktank, mem0, Zep, Obsidian, YouTrack, Jira, GitHub …) | the organisation |
| **Harness**: what runs the agents | Claude Code, Cursor, Codex … | either of the above |
| **Binding**: which tool provides each capability | the organisation, per company/team | — (it is the only place where names meet) |
| **Secrets**: what gives access to a tool | whoever operates the place where the secret is used: the user for a machine, the administrators of the repository for CI | the process, the binding and every compiled file |

The test for the whole design: **replacing a tool means editing only the binding.** Replacing a
harness means adding a compile target, a target section in the binding and the adapters' wiring
for it. Neither touches the process or the repositories by hand.

Bahamas itself is generic. It is a product offered to other organisations, as thinktank is (Q5).
Nassau's process and bindings are its first content, kept in a separate, private repository (§9).

## 3. Non-goals

- **Not a knowledge store.** Knowledge goes through the binding; any store with an adapter will do.
- **Not a tracker or a CI system.** Bahamas uses them through the binding.
- **Not a chat client.** The coordination layer (§6.3) dispatches agent sessions and collects
  decisions. Conversations stay in the harness.
- **No process content.** Bahamas ships the compiler, the formats and the plumbing. "Review until
  GREEN" is one organisation's rule, not Bahamas's.

## 4. Concepts

- **Process source.** Markdown written in **capabilities**, not tools. It has placeholders
  (`{{knowledge.record_finding}}`, `{{tracker.claim}}`, `{{roles.reviewer}}`) and sections
  tagged by applicability (`deploys`, `has-plans`, `multi-repo` …). A section may be marked
  `optional-if-unbound` (see Binding). The source is versioned with semver: a new rule or a
  tightened parameter is a minor bump; any change to an existing rule's obligation, its removal
  or its inversion is a major bump.

  A process also names its tools in prose and describes how one of them behaves ("Crew refuses
  until GitHub reports the PR merged"). Such text is false under another binding even though the
  capability is bound, so dropping a section does not help. Adapters therefore also supply a
  **display name** (`{{tracker.name}}`) and named **notes** per capability
  (`{{tracker.set_state.note.merge_guard}}`): prose about what the tool enforces or leaves to the
  agent. A note the adapter does not supply compiles to the source's stated fallback, or to nothing.
- **Capability vocabulary.** A small, fixed set, extended deliberately (§9a):
  - tracker: `claim`, `set_state`, `link`, `file`, `read`, `comment`, `next`, `release`
    (hand-off);
  - knowledge: `ask`, `brief(path)`, `record_convention`, `record_finding`, `retire_rule`,
    `import_document`;
  - code host: `open_pr`, `merge_state`, `delete_branch`;
  - CI: `runs(branch)`, `status(pr)`;
  - agent roles: owner, coordinator, implementer, reviewer;
  - deployment: `live_revision`;
  - workspace: `create_worktree` (a worktree or a worktree set), `remove_worktree`; provided
    by Bahamas itself.

  Each capability has a **signature**, e.g. `record_convention(text, polarity, authority,
  component)`, which the adapter maps. An adapter that cannot carry an argument declares it
  dropped (e.g. mem0 has no `authority`), and `explain` shows that. The keys of the notes an adapter
  may supply belong to the vocabulary too, or a process and another vendor's adapter could not meet.
  Adding a note key is a minor change, because a missing note falls back. Keys that start with `x_`
  are private to an organisation and stand outside the vocabulary.

  The process defines what a role does. The binding's **target section** (per compile target) says
  how it is realised: which agent type and model spawn an implementer, or that a harness has no
  subagents and the coordinator does both. Model names appear only there. `AGENTS.md` is read by
  several harnesses, so its target section names no model and no agent type
  ([P1 plan](02-P1-COMPILER.md), §5). Where a binding says nothing about a role, the process's own
  wording applies, which has to be true in any harness.
- **Adapter.** Per tool (e.g. thinktank, Crew, GitHub): for each capability it provides, the call
  template, display name and notes, and per harness the wiring it needs (MCP registration, hooks,
  skills). An adapter is declarative data: `bahamas` executes no code from it. Shipped with Bahamas
  (bare, GitHub) or by the tool's vendor. The Crew and thinktank adapters start in `nassau-process`,
  so that a change to the version 0 contract does not need a cyber PR each time; they move to cyber,
  their vendor's repository, by a CYB ticket once the contract is stable. The unit an adapter covers
  is the surface the agent calls (an MCP server, a CLI), not the vendor — which is why YouTrack and
  Jira through Crew are one adapter, hence one binding, the tracker being a binding parameter
  (`tracker_kind`).

  Bahamas is offered to other organisations (Q5), so the adapter format is a **published
  contract** from P1. It is documented for vendors who are not Nassau, and comes with a conformance
  check, `bahamas adapter check`, that a vendor runs against its own adapter. The check is static:
  schema, signature coverage and declared drops. It does not prove that the templates work against
  the tool. P1 publishes the contract as **version 0**, which may break until P2b's gate is met;
  after that it is versioned under §9a's vocabulary rule.
  Bahamas's own adapters (bare, GitHub) are written against that contract like anyone else's.

  A knowledge adapter declares its **delivery modes** per harness:
  - hook-injected (Claude Code);
  - materialised file (cyber's `BriefingMaterializer` and `.cursor/rules/thinktank.mdc` already
    do this);
  - tool call on demand.

  L3 is reached when the harness's mode is wired.
- **Binding.** For one organisation or team: which adapter provides each capability,
  organisation-wide parameters (e.g. `tracker_kind`), and a **target section** per compile target (how
  each role is realised, which delivery mode the knowledge adapter uses). A binding never contains rules.

  A capability may be bound to `unavailable`. A section the source marks `optional-if-unbound`
  is then left out; a section without that mark fails the compile, unless the source gives a fallback
  text for the call in question. The binding may then declare
  a **waiver** for that section — a reason, an owner and an expiry — which `explain` and the
  catalog show. A waiver is the only way a rule is loosened, and it is visible, not silent. Waivers are not
  built yet: nobody needs one, and until then such a compile fails ([P2b plan](06-P2B-INIT-AND-OVERLAYS.md), §2).
- **Binding parameters.** Per repository, in the manifest, under the name of the adapter, e.g.
  `[params.github]` with `repo = "tweggen/cyber"`. The compiler
  refuses a manifest missing a parameter its adapters declare required.
- **Profile.** Per kind of repository, such as `service`. The process defines it as a set of tags, so it
  decides which tagged sections apply. Which suites to run stays in the repository's `CLAUDE.md` ([P2b plan](06-P2B-INIT-AND-OVERLAYS.md), §3).
- **Overlay.** A team or repository may add to the process. An overlay is **additive**: it may
  add rules and may move a declared, ordered parameter in its tightening direction
  (`review.min_rounds` up, `plan.required_above_lines` down). It may not delete or edit source
  text; the compiler rejects that mechanically. Whether an added rule weakens the process is a
  review question, caught by the overlay PR, not by the compiler. Overlays are in the repository of the
  process, and a repository chooses them in its manifest ([P2b plan](06-P2B-INIT-AND-OVERLAYS.md), §4).
- **Manifest** (`.bahamas.toml` in a repository) and **lockfile** (`.bahamas.lock`): which process
  version, binding, binding parameters, profile, overlays and compile targets, pinned to exact
  versions and digests, a digest of each output file, and the Bahamas version that produced the
  output. Profile and overlays come with P2b. The adoption level is not written down, because it follows from
  the rest ([P2b plan](06-P2B-INIT-AND-OVERLAYS.md), §2). A monorepo declares `[[roots]]`, each with its
  own profile and binding parameters; compiled output per root uses nested instruction files.
- **Compiled output.** The concrete files the harnesses read:
  - a `<process>.md` that `CLAUDE.md` imports with `@` (a delimited section is the fallback for
    harnesses without imports);
  - `AGENTS.md`, for harnesses that read it (Claude Code reads it directly from
    v2.1.277, by default only when there is no `CLAUDE.md` in the working directory or above it;
    otherwise through `@AGENTS.md`);
  - `.cursor/rules/*.mdc`, for Cursor, now called Grok Build according to its documentation's new
    address and secondary sources (Claude Code does not load them; `/init` can read them);
  - the hooks, skills and MCP configuration the binding requires (§6.4).

  A repository chooses its targets. Some harnesses read several of these files and would show the
  same process more than once ([P1 plan](02-P1-COMPILER.md), §2).

  It is generated, checked in, and never edited by hand.
- **Adoption level.** How far a repository has moved. Each level is usable on its own. L2 and
  L3 are independent, not a ladder: cyber reached knowledge before tracker.

  | Level | Adds |
  |---|---|
  | L0 | a pointer to the process only (read it, no tooling) |
  | L1 | the compiled process for this repository, with `bahamas check` in CI |
  | L2 | the tracker binding: tickets, claims, states. The process text names the tracker's tools, and each machine has them; Bahamas checks only the text ([P2c plan](05-P2C-WIRING.md), §7) |
  | L3 | the knowledge binding: hooks, briefing, recording duties |
  | L4 | after-merge automation (§6.2) |

- **Workspace.** A checkout spanning several repositories, described by `bahamas.workspace.toml`:
  the repositories, their paths, the process version they all pin, and an optional shared
  profile.
- **Worktree set.** For one ticket in a workspace: the same branch name in each affected
  repository, one worktree per repository, linked PRs, and removal as one unit.

### Why compile instead of loading source plus binding

The agent should see the shortest **concrete** text:
- This section used to assume that abstract wording is longer than concrete wording. P1 measured it: the source alone
  has fewer words than either compiled text, and in bytes it lies between the two. But an agent would need the
  binding and the adapters as well. Together they are longer than the compiled text, by 47 % (house) and 37 % (bare)
  in words, and by 73 % and 56 % in bytes:

  | Nassau's process, 2026-12-27, for `claude-md` | Words | Bytes |
  |---|---|---|
  | written by hand, before P1 | 1651 | 9913 |
  | source alone, with its `process.toml` | 1609 | 10621 |
  | source with the house binding and its adapters | 2643 | 18826 |
  | compiled with the house binding | 1801 | 10893 |
  | source with the bare binding and its adapters | 2291 | 15777 |
  | compiled with the bare binding | 1677 | 10115 |

  With the house binding, the compiled text is about 10 % longer than the one written by hand: every `gh` call
  names its repository now, and one rule was added. Tokens were not measured.
- Every rule would need a mapping from capability to tool, which the model can get wrong.
- A shared text carries sections that do not apply.

Source plus binding is how the process is written. The compiled output is what agents read. The
drift between them is caught by `bahamas check` in CI. This is the pattern the cyber repository
already uses for `registry_tool.py stamp/validate` and the `wwwroot/scripts` sync.

**Scale note.** Compiling is for correctness, not context. The compiled process is about 10 kB, or
roughly 2.5k tokens. The real savings come from moving component-only material out of the
always-loaded files and into knowledge that is delivered by path. Cyber shows both halves: in
October 2026 its `CLAUDE.md` and its knowledge briefing were loaded in full, at about 16k tokens
each. Since then component material has moved out of `CLAUDE.md` (CYB-396), which is now about 3k
tokens, and sessions get a digest of the briefing instead of all of it (CYB-398). It is a binding
concern (§5(a), `bahamas init`), not the process's.

## 5. The three cases

- **(a) Existing repository.** `bahamas init`:
  1. detects any existing `CLAUDE.md`, `AGENTS.md` or Cursor rules, the name of the repository and its
     main branch;
  2. proposes a manifest at L1 and writes the lock;
  3. hands the existing file to an agent session with a fixed prompt that proposes the split.
     Before P5 that session is started by whoever runs `init`; from P5, by the dispatcher.
     `init` itself is deterministic (detect, propose manifest, write lock). The split:
     - process-like rules are flagged for the process or an overlay;
     - repository facts stay;
     - component-only material moves to a document in the repository, which is offered to the knowledge
       binding after the merge (`knowledge.import_document`; with thinktank, the `thinktank-extract` import).

  The result is a PR for a human to review, never a direct push.
- **(b) Workspace.** `bahamas workspace init` writes the workspace manifest. The workspace
  manifest pins one process version for all its repositories; `bahamas check` at workspace level
  refuses a member whose lock disagrees. Repositories keep their full compiled process, so
  each one still works standalone and its own `bahamas check` holds. The workspace's compiled
  file carries the workspace-level sections (worktree sets, linked PRs) and the pin, and imports the
  process text from one member (`@<repo>/<process>.md`) instead of holding a copy. The import is
  needed because of how Claude Code loads `CLAUDE.md`: from the working directory and every ancestor
  at launch, and from a subdirectory when a file there is first touched. After `/compact` it reloads
  only the root one; a subdirectory's returns when a file there is touched again. Without the
  import, a session started at the workspace root would lose the process at its first compaction. A
  session therefore sees the process text once from the root and once per repository it touches,
  always at one version. Two P4 questions follow: whether the repeats cost enough to avoid, and how
  the root copy deals with parameters of the member it came from, such as `tracker_project`.
  Tickets that span repositories get worktree sets (§4).
- **(c) New project.** `bahamas new --profile frontend` scaffolds a project with the manifest
  already at the chosen level. It provisions what the binding needs (tracker project, knowledge
  scope), each provisioning step confirmed by a human.

## 6. Architecture: three layers, one security boundary

### 6.1 Distribution: the `bahamas` CLI

- **One binary.** `bahamas` is written in **Go** and ships as a single static binary per platform
  (Q3). Bahamas itself needs no runtime on a developer machine or in CI, which matters at the scale
  of Q7. (An adapter's call templates may still need their tool, such as `gh`.) Go is a third
  language next to cyber's .NET and Python, so no code is shared with Crew's Python clients.
  Releases are signed (§6.4).
- Commands, with the phase that delivers each:
  - `sync` (compile and write), `check` (for CI) and `adapter check` (§4, Adapter) — P1. What
    `check` verifies grows with the phases:
    - P1: the compiled output equals the compiler's output for inputs given as arguments;
    - P2a: the inputs come from the lock, and the digests of the source and its adapters are verified too;
    - P2b: overlays are additive;
  - `check --digests-only`: the checked-in files match the output digests in the lock. It needs no
    source, has to be asked for explicitly, and is never a silent fallback for the full check — P2a;
  - `upgrade` (bump the lock and recompile) — P2a;
  - `init` and `explain <file>:<line>` (where a compiled line came from: source, version, overlay,
    dropped arguments) — P2b;
  - `workspace init` — P4;
  - `new` — P6.
- **Fleet rollout.** This is planned work, not a possibility kept open: the 300-service organisation
  is a real prospect (Q7). Process versions are dependencies. An upgrade bot opens PRs across
  repositories: canaries first, then by profile. A major bump comes with migration notes. A catalog
  shows each repository's version, level and drift.
- **Build vs adopt.** To decide per item in the phase that needs it (P4, P6):

  | Need | Candidates | Leaning |
  |---|---|---|
  | Re-applicable templates for scaffolding and updates | `copier` (stores answers, `copier update` re-applies template changes), cookiecutter (no update), Backstage Scaffolder | the Scaffolder where Backstage already runs, copier otherwise; the compiler stays our own, because placeholder binding and the additive-overlay check are not templating |
  | Upgrade PRs across many repositories | Renovate (custom/regex managers can bump a version in any file), Dependabot | adopt Renovate for the bump; regenerate in a CI job that commits `bahamas sync` onto the bot's branch (or self-hosted Renovate with `postUpgradeTasks`); canary order by per-profile `minimumReleaseAge` in the compiled Renovate config |
  | Catalog of repositories and their levels | Backstage software catalog, a generated static page | start with a generated page; Backstage where the organisation already runs it |
  | Multi-repo checkouts | Google `repo`, `meta`, plain manifest | own small manifest. `repo start <branch> --all` already is a worktree set, and `repo init --worktree` uses git worktrees; Bahamas's worktree set follows the one-worktree-per-ticket-beside-the-checkout model and interoperates with `repo` where present |

### 6.2 Automation: event-driven steps that need no judgement

Today an agent does these steps after being told "merged". They become handlers on code-host,
CI and deploy events:
- **On merge:** move the ticket to Done (only the merged one, confirmed against the code host),
  delete the branch (where policy allows), and remove the worktree or worktree set if it lives
  on a managed runner. Report the changed paths to the knowledge binding (cyber's
  `source-changes.yml`); the re-import itself needs a model and is dispatched as a session
  (§6.3) or stays a coordinator duty until P5.
- **On deploy:** record the live revision, so "is it live?" becomes a lookup.
- **On a superseding convention:** retract the rule it supersedes, so the briefing never serves
  two contradicting rules.

These run in the organisation's CI or as a small service. They use the binding, so they work
with any tracker, knowledge store and code host that has an adapter. What a handler executes for a
vendor's adapter is open: call templates are written for an agent to follow, not for a program to
run. That is a P3 design question and not part of the version 0 contract.

### 6.3 Coordination: dispatcher and decision inbox

- **Dispatcher.** Starts headless sessions: `claude -p` with `--permission-prompts none` and
  `--output-format stream-json`, or the Agent SDK, locally; `claude --cloud` or a routine for
  hosted sessions; other harnesses' equivalents. Each session is tied to a ticket and a worktree
  or worktree set, holds a lease, and is visible on a board: ticket, step, review round,
  blocked-by, last activity. A human attaches only when they want to.
- **Decision inbox.** The human's only queue:
  - plans to approve;
  - open questions a plan raised;
  - PRs ready to merge, including stacking notes ("merge #181, not #180");
  - things to check after a deploy that the agents could not verify ("bundle pills in both
    themes").

  Each item carries what was decided before and links to the evidence.
- **Collision rules.** No two sessions on one worktree, and no session touching a worktree it did
  not create. The dispatcher enforces these; they are no longer memory rules.

This replaces the current way of working: one browser window per session, with the owner
relaying merges and answers between them.

### 6.4 Security

Compiled output includes code that runs on every developer machine and in CI. A compromised
process repository or adapter is a supply chain into every adopting repository. Claude Code runs
a project's hooks in `-p` and SDK sessions even in an untrusted folder. Therefore:
- Repository-shipped hooks may run on developer machines and in CI (Q8). In return, everything
  Bahamas distributes is signed. That covers the `bahamas` binary and its checksums, the adapter
  packages and the compiled hooks they carry. Signing is in scope (owner, 2026-12-27) and has to
  be in place before the first release to an organisation outside Nassau. The owner holds
  the key, an SSH key only for this purpose (owner, 2026-12-29; [P2c plan](05-P2C-WIRING.md), §6). Keyless signing from
  the release workflow was not chosen, because it ties the signer's identity to the code host, and that is to
  change (§7).
- Releases are signed from `v0.4.0` on. The workflow makes a draft, and the owner repeats the build, signs its checksums
  and publishes it ([`releasing.md`](../releasing.md)). The versions before are pre-releases for evaluation and stay
  unsigned. The repository is public, so anyone can build Bahamas, but `go install` from source is not a supported
  installation for adopters.
- Hooks, skills and MCP configuration come only from adapter packages that are versioned, digested
  and signed **by their publisher**. Bahamas's key vouches only for what Bahamas ships. The manifest of
  the repository names the signer it accepts for each adapter, and `sync`, `upgrade` and `check` refuse a
  package signed by anyone else. The binding cannot name it, because it is in the same repository as the
  package. An adapter that is only text needs no signature ([P2c plan](05-P2C-WIRING.md), §6).
- The lockfile pins the digests, and `bahamas check` verifies that the checked-in wiring is exactly
  what the pinned packages produce. An upgrade PR changes a pinned digest, never hook text in place.
  This check is the only guard for the checked-in copy. It protects branches that passed CI, not a
  developer who checks out an unreviewed branch.
- Compiled output never contains a secret. Whoever operates the place where a secret is used owns it (§2; owner,
  2027-01-02). An adapter names only the variable that it needs, never a value and never a store. Each place fills the
  variable from what it has, so no part of Bahamas may depend on the vault of one tool.
- The dispatcher verifies the lock before it starts a headless session, because `claude -p` and
  the Agent SDK run a project's hooks even in a folder nobody has trusted. If verification fails, it
  starts no session in that checkout. Where a session has to run on unverified content, its hooks
  are switched off from outside the checkout:
  - `--bare` skips hooks, skills, MCP servers and also `CLAUDE.md`, so the process text has to be
    passed explicitly, and it needs an API key instead of the subscription login;
  - `--settings '{"disableAllHooks": true}'` on the command line turns hooks off for that run and
    keeps `CLAUDE.md`. Whether it also stops hooks that come from plugins or skills has to be tested
    before P5 relies on it. The same key in user settings is not enough, because a project's
    settings file overrides it;
  - in the SDK, `settingSources` without `project` and `local` leaves out the project's hooks and
    its `CLAUDE.md`.

## 7. Phases

Each phase is shippable and is piloted on **cyber + backer** — two repositories, both already on
Crew and on Nassau's process — plus **`nassau-studio` itself on the bare binding at
L1**, from P2a, when the lock exists. That repository is public, so its checked-in
process is the bare compile, for outside contributors and their agents (§9).

| Phase | Delivers | Gate (done when) |
|---|---|---|
| **P0** Bootstrap | this repository on a code host, a tracker project, a knowledge scope; owner answers to §10 | Q1, Q2, Q4–Q8 answered; Q3 provisionally — **met 2026-12-27**: `tweggen/nassau-studio` and `tweggen/nassau-process` on GitHub, YouTrack project STU and its own thinktank, every question answered (§10) |
| **P1** Compiler | source format with capabilities, signatures, placeholders and tagged sections; adapter and binding formats, the adapter format as a published contract with a conformance check (Q5); `bahamas sync`, `bahamas check` and `bahamas adapter check` as a single Go binary (Q3); release packaging, with binaries per platform and checksums from a release workflow, used by cyber's CI (Q5); a small public example process in `nassau-studio`, as test fixture and as the documentation's example; instruction text only, since hooks, skills and MCP configuration are emitted from P2c; three targets (Q4): `<process>.md` imported by `CLAUDE.md`, `AGENTS.md`, and `.cursor/rules/*.mdc`; documentation for adopters outside Nassau (Q5); Nassau's process rewritten as source, compiled under the Crew+thinktank binding and the bare binding (§9), with the sections the bare binding cannot serve marked `optional-if-unbound` in the source (waivers wait, see the row of P2b); the Crew and thinktank adapters that the house binding needs, written in `nassau-process` while the contract is version 0; a measurement of abstract against concrete wording on that source | cyber's checked-in `NASSAU-PROCESS.md` is compiler output; changing one binding row changes only the lines that use it; CI fails on a hand edit; Nassau's process compiles under both bindings to all three targets, and the bare output contains no name or behaviour of an adapter it does not bind (`cru_*`, Crew, thinktank, YouTrack); no literal `gh` command remains in the process source. The change to cyber is a CYB ticket that the owner files, and the gate closes when its PR merges |
| **P2a** Manifest and lock | `.bahamas.toml`, `.bahamas.lock`, binding parameters per repository, `bahamas check` against the lock and `bahamas check --digests-only`, `upgrade` ([P2a plan](03-P2A-MANIFEST.md)) | backer at L1 by a hand-written manifest instead of its hand-made copy of the process, CI green; `nassau-studio` at L1 on the bare compile, with the digest check green in public CI and the recompile green in `nassau-process`; cyber's pins moved into its lock (a CYB ticket); one new version of the process, at least a minor one, has reached all three through `upgrade` — **met 2026-12-29** with process 1.1.0 |
| **P2b** Init and overlays | `bahamas init` with the instruction-file split (case a), overlays with the additive check, profiles, `explain`; without waivers ([P2b plan](06-P2B-INIT-AND-OVERLAYS.md)) | a repository adopted at L1 by `bahamas init` in one reviewed PR; an overlay that edits or deletes source text is rejected — **met 2027-01-02** with Karawan |
| **P2c** Wiring | hooks and skills for Claude Code (L3), from adapter packages that are signed, versioned and pinned by digest in the lock; signed releases. MCP configuration stays with the tools' installers until a server needs neither a secret nor a path of the machine. It depends on P2a, not on P2b ([P2c plan](05-P2C-WIRING.md)) | `nassau-process` is at L3, with its wiring written by `upgrade` and verified by `check`, and one new version of the package has reached it that way. cyber cannot be that repository, because its hooks are the source of what thinktank publishes ([P2a plan](03-P2A-MANIFEST.md), §9) — **met 2026-12-31** |
| **P3** After-merge automation | merge and deploy handlers (§6.2) through the binding | in cyber, a merge moves the ticket to Done and reports the changed paths, with no agent involved; the live revision is recorded on deploy |
| **P4** Workspaces | workspace manifest, worktree sets, linked PRs (case b) | one ticket that touches two parts of `nassau-suite`, such as QBX and a plugin, runs end to end as one worktree set |
| **P5** Dispatcher and inbox | headless sessions, leases, board, decision inbox (§6.3) | the owner runs a ticket from claim to merge without opening a session window, answering only inbox items |
| **P6** Fleet | `bahamas new` (case c), upgrade bot, catalog, canary rollout | a minor process bump reaches both pilot repositories as bot PRs, the canary repository first; one repository has been created by `bahamas new`; the catalog shows version and level |

P1 and P2 bring most of the value. P3 removes the most toil. P5 is the largest and the
most uncertain, and it should be designed only after P3 shows which steps are left for agents
and humans. Because of Q7, P6 is planned work.

P1 is larger than first costed, because of Q4's third target and Q5's adapter contract and
external documentation. P2a was cut down for the same reason when it was planned (2026-12-28), and
the wiring became P2c.

**Stop gates.** P3 starts only after ten tickets each in cyber and backer have gone
claim-to-merge on compiled output and at least one minor process bump has shipped through
`upgrade`. If after P2 no second binding and no second profile are in use, P3 does not start, and
the plan goes back to the owner. (This gate was written when Bahamas could stop at P2 and leave
`nassau-process` with a single compiled file. Q5 and Q7 make Bahamas a product, so the gate now
pauses the plan instead of ending it.)

**What "in use" means (owner, 2026-12-27).** A binding counts as "in use" when its compiled output is
checked in and passes CI in at least one repository. `nassau-studio` can meet this for the bare
binding, although Nassau's own sessions there work under the house binding (§9), so the gate does
not show the bare binding in daily use. The stricter alternative, a repository that takes ten
tickets on the bare binding with no house tooling, was not chosen.
The same holds for a profile (owner, 2026-12-30; [P2b plan](06-P2B-INIT-AND-OVERLAYS.md), §11).

**A third binding: the code host.** The two P1 bindings differ in tracker, knowledge and hooks,
but both use GitHub as code host and CI, so P1 never tests whether those capabilities are really
abstract. The owner means to leave GitHub eventually, for [OpenCommit](https://opencommit.eu), a
Forgejo host run by a Dutch non-profit foundation (owner, 2026-12-28). Codeberg was named before, but
its terms of use exclude projects written mostly by AI tools and most private repositories; those of
OpenCommit allow both, private repositories for a fee. A server of our own is not planned. Decided on
the same day: the house binding with an adapter for Forgejo in place of GitHub is the third binding,
and it is built once the move is planned. It is then §2's acceptance test: if the move takes more than
an edit to the binding, the design is wrong somewhere. It belongs to no phase.

## 8. Evolving the process

Technology and experience move faster than any document. Process changes are therefore treated as
experiments:
- A rule change ships as a version.
- It goes to canary repositories first.
- It is judged by a few measured signals: review rounds per PR, defects found after merge, time
  from claim to merge, and owner interventions per ticket.

Sources: review rounds from the PR review log, defects from tracker links (`caused by`), durations
from tracker timestamps, interventions from the dispatcher (P5). The baseline is taken from CYB and
`gh` before P1, as its first ticket; interventions have no dispatcher then, so their baseline is
counted by hand. Below roughly thirty tickets per arm the signals rank hypotheses; they do not
decide.

A rule that does not pay for itself is removed, and the removal is a version too. New harnesses
and model roles arrive as compile targets and binding rows, not as edits to 300 repositories.

## 9. Repositories

- **`tweggen/nassau-studio`** (GitHub, **public**): the generic tool. It holds the compiler,
  the formats and the CLI, the bare and GitHub adapters, and the automation handlers, and any
  organisation can use it. Its checked-in compiled process is the **bare** compile: what an outside
  contributor's agent reads, with a checked-in `docs/DECISIONS.md` and no hooks. GitHub Issues takes
  outside reports, because outside adopters cannot file in a private YouTrack. Nassau's own work
  queue is YouTrack project **STU**, with its own thinktank (Q2); an accepted issue gets an STU
  ticket that links to it. Nassau's sessions add the house binding through local, uncommitted
  configuration, which says that it replaces the checked-in process ([P2a plan](03-P2A-MANIFEST.md), §8).

  The bare compile publishes that version of Nassau's process text, which the owner accepted on
  2026-12-27. The source stays private, so CI here cannot recompile it, least of all for a pull
  request from a fork. Public CI therefore runs `bahamas check --digests-only`, which catches a hand
  edit without the source. CI in `nassau-process`, which has the source, recompiles the same files
  every night, and catches an edit that changed both a file and its digest. That is detection after
  the merge, not prevention. It is acceptable here because the bare compile carries no hooks and the
  owner merges every PR. The owner accepts the house compile in QBX, which is
  public too (2026-12-28); backer, also public, has had a copy of that text since 2026-12-24.
- **`tweggen/nassau-process`** (GitHub, **private**): Nassau's content. It holds the process
  source, profiles, overlays, the Nassau bindings and, until the contract is stable, the Crew and
  thinktank adapters. The first binding is Crew+thinktank, the house binding: GitHub for
  repositories and CI, YouTrack, thinktank. The second is the bare binding: GitHub Issues for the
  tracker, a checked-in `docs/DECISIONS.md` for knowledge, no hooks. A third is proposed for another
  code host (§7). Its compiled output is what cyber, backer, `nassau-studio` and later
  repositories check in.
- **cyber/thinktank**: unchanged in role. Documents how thinktank fulfils the knowledge capability
  (the thinktank adapter, vendor-shipped once the contract is stable, plus a section in
  `docs/manual/chapters/04b-ai-agent-coder.md`) and gains no process features (owner decision,
  2026-10-13).

## 9a. Governance

- **Ownership.** `nassau-process` has CODEOWNERS with a required review from a
  process-maintainer group. A GitHub team needs an organisation, so on the owner's personal account
  CODEOWNERS names users.
- **Vocabulary.** Adding a capability to the vocabulary is a major version of Bahamas's format,
  reviewed in `nassau-studio`.
- **Support window.** Process majors N and N-1 are supported; the catalog lists repositories
  outside the window.
- **Exceptions.** Waivers (§4, Binding) with an expiry are the only exception path. Until they are built
  there is none.
- **Catalog first.** The catalog is first an inventory — ownership, harness, level — before any
  rollout.

## 10. The owner's answers

All eight questions were answered on 2026-12-23 and 2026-12-27; the record with reasons is
CYB-526. Each entry gives the question, then the answer and where it is applied.

- **Q1 Name and home.** *Name of the tool and of the content repository; code host and owner?*
  The tool is **`tweggen/nassau-studio`**, public. The content is **`tweggen/nassau-process`**,
  private. Both are on GitHub under the owner's personal account. Public tool and private content
  is the split Q5 implies: the tool is the product and Nassau's process is not (its bare compile is
  public, §9).
- **Q2 Tracker and knowledge.** *A new YouTrack project or tickets under CYB? A new thinktank
  notebook or a scope in `Cyber2`?* A new project for both: YouTrack **STU** and its own
  thinktank. The first answer (2026-12-23) was CYB and `Cyber2` until P0. It was revised on
  2026-12-27, because that interim would have ended as soon as P0 did.
- **Q3 Implementation language.** *Python, .NET or Go?* **Go**, a single binary. This follows from
  Q7: an adopter installs no runtime (§6.1).
- **Q4 Targets for P1.** *`CLAUDE.md` and `AGENTS.md` only, or Cursor rules from the start?*
  **All three**, so the target abstraction meets a genuinely different format before it hardens
  (§7, P1).
- **Q5 Generic product.** *Offered to other organisations, as thinktank is?* **Yes, from P1.**
  Adapter contracts, external documentation and packaging are deliverables from the first phase
  (§2, §4 Adapter, §7).
- **Q6 Second binding.** *Which second binding does P1 compile under?* **The bare binding**, as
  proposed. It is the path a new organisation arrives on, and `nassau-studio` checks in its compile
  (§9). A variant of the house binding is proposed as a third, to test the code host
  (§7).
- **Q7 Scale.** *Is the 300-service organisation a real prospect or a design horizon?* **A real
  prospect.** P6, the catalog, the upgrade bot, canary rollout and harness diversity are planned
  work (§6.1, §7).
- **Q8 Hooks and signing.** *May repository-shipped hooks run, and who signs adapter packages?*
  Hooks may run. **Signing is included** and covers the binary, its checksums and the adapter
  packages (§6.4). This was revised on 2026-12-27; the first answer was "unsigned, as today".
  The owner holds the key, an SSH key only for this purpose (2026-12-29, §6.4).

**Decided at the start of this repository (owner, 2026-12-27):**

- **Name:** Bahamas, with the command `bahamas`. The earlier name, Studio, clashed with WordPress
  Studio, which installs a command called `studio`. Trademarks have not been checked.
- **Licence:** Apache-2.0. It is permissive and grants patents, which suits outside vendors who
  write adapters.
- **Go module path:** `go.nassau-records.de/bahamas`, a vanity path on a domain the owner controls,
  so that moving the code host does not change the import path.
- **Trackers:** GitHub Issues takes outside reports and STU is the work queue (§9).
- **Process text:** it stays in cyber as `NASSAU-PROCESS.md` until P1 rewrites it as source in
  `nassau-process`, so that two versions do not exist before then.
- **Signing:** the owner signs with an SSH key; decided on 2026-12-29 with the P2c plan (§6.4).

## 11. Risks

- **Overengineering.** Q5 and Q7 raise this risk: a product with a real fleet prospect invites
  building P6 before P1 has proved itself. Mitigated by phase gates and the stop gates in §7:
  P3 waits for ten tickets per pilot repository and one minor bump through `upgrade`, and the plan
  returns to the owner after P2 if no second binding and no second profile are in use. The
  signals in §8 rank, they do not decide, below about thirty tickets per arm.
- **Capability vocabulary too abstract or too narrow.** Only one real binding exists today.
  Mitigated by compiling Nassau's process under two bindings from P1: the Crew+thinktank
  binding, and the **bare binding** (§9). The bare binding is also what most of a
  300-repository fleet starts on (L0/L1), so it is not a test fixture. Both share GitHub as code
  host and CI. The proposed third binding (§7) covers that gap.
- **Bahamas's own distribution.** A Go binary that other organisations install is itself a supply
  chain, and the adopter cannot inspect it as easily as a script. Mitigated by signed releases
  and checksums (§6.4, Q8). The vanity import path adds the domain that answers for it to the same
  chain.
- **Compiled files edited by hand.** Mitigated by `bahamas check` in CI and a header naming the
  source and version.
- **Supply chain through hooks.** Mitigated by signed, digested adapter packages and the
  headless rules in §6.4.
- **Harness changes.** Mitigated because targets are isolated. A harness's instruction format
  changing touches one compile target.

## 12. Review log

- 2026-10-13: drafted. Fable review pending.
- 2026-10-13: Fable round 1 — NOT GREEN, 19 required changes and 8 nits, all accepted and
  applied.
- 2026-10-13: Fable round 2: NOT GREEN, 6 required changes (cross-references) and 6 nits, all
  applied.
- 2026-10-13: Fable round 3: NOT GREEN, 4 required changes and 6 nits, all applied.
- 2026-10-13: Fable round 4: GREEN; closing nits (the `studio` pilot in §9, status line) applied.
- 2026-12-27: the owner's answers to §10 (CYB-526) written into §10 and applied to the header,
  §2, §4, §6.1, §6.4, §7, §9 and §11. P0's gate is met. The Codeberg binding was added as a
  proposal. This revision has not been through a Fable round.
- 2026-12-27: Fable round 1 of the revision (STU-3): NOT GREEN, 9 required changes and 12 nits.
  All nine applied. One recommendation was not followed: the reviewer would have kept Nassau's
  compiled process out of the public repository, but the owner had already accepted publishing it.
  The definition of "in use" for the stop gate (§7) went to the owner as a proposal.
- 2026-12-27: Fable round 2 of the revision: NOT GREEN, 3 required changes (what `check` verifies in
  which phase, wiring missing from P2a, who writes the house adapters) and 10 nits. All three and
  nine of the nits applied. What a target section means for `AGENTS.md` is left to the P1 plan.
- 2026-12-27: Fable round 3 of the revision: GREEN. Closing nits applied. Not verified by any round:
  Cursor's rule format, the Renovate, copier, Backstage and `repo` claims in §6.1, Codeberg's CI
  options, and which issuers Sigstore accepts.
- 2026-12-27: two owner decisions applied after the GREEN round, without another round: the product
  is renamed from Process Studio to Bahamas throughout, and "in use" in the stop gate (§7) is
  decided as proposed.
- 2026-12-27: small changes from the P1 plan (STU-4) applied to §4 and reviewed together with that
  plan, whose §12 lists them.
- 2026-12-28: changes from the P2a plan (STU-31), reviewed together with it: P2a is manifest and lock, the wiring is
  P2c, profiles and `explain` are in P2b (§4, §6.1, §7, §9), and OpenCommit takes the place of Codeberg as the code
  host to move to, and backer that of QBX as the pilot (§7).
- 2026-12-29: changes from the P2c plan (STU-33), reviewed together with it: what L2 means (§4), the manifest names the
  signer (§6.4), and P2c is hooks, skills and signatures without MCP configuration (§7).
- 2026-12-30: with `v0.4.0`, as the P2c plan says in its §13: releases and packages are signed (§6.4).
- 2026-12-30: changes from the P2b plan (STU-62), reviewed together with it: waivers wait, a profile is only a set of tags, the
  level is not written down, overlays are in the repository of the process, and what `init` detects (§4, §5, §6.1, §7, §9a).
- 2027-01-02: secrets have an owner (STU-85), decided by the owner before P3, whose handlers are the first part of Bahamas that
  needs access to a tool (§2, §6.4).
