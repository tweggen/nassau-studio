# P2c: wiring

**Status:** approved by the owner on 2026-12-29, with the recommended answers to all questions of §11. Complete since
2026-12-31 (§12).
**Ticket:** STU-33. **Written against:** `f2e42e6` of this repository.
**Implements:** phase P2c of [`01-PROCESS-STUDIO.md`](01-PROCESS-STUDIO.md) (§7), called "the design" below, in a smaller
cut (§2). A bare § means a section of this plan. "P2a" is [`03-P2A-MANIFEST.md`](03-P2A-MANIFEST.md); its §9 is where
this plan starts.

---

## 1. What P2c delivers

A repository gets the hooks and skills of its tools the same way as its process text: `bahamas upgrade` writes them,
they are checked in, and `bahamas check` finds a change by hand. Today an installer copies them into each checkout,
outside of Git. So they are missing in a fresh clone and in a worktree, and nobody sees which version runs where.

Hooks are programs that run on every developer's machine. So P2c also brings signatures (STU-8), and it decides who
signs and how.

**Decided by the owner on 2026-12-28 (P2a, §12):** thinktank owns what its hooks and its skill contain, Bahamas brings
them into the repositories, thinktank's installer looks after each machine, and cyber keeps its own files.

## 2. The cut

| | In P2c | Not in P2c |
|---|---|---|
| Harness | Claude Code | Codex, Cursor (§8) |
| Wiring | hooks and skills | MCP configuration (§7) |
| Signatures | packages with wiring, and the checksums of Bahamas's releases | adapters that are only text |
| Roles | nothing new (§9) | an output per role |

**MCP configuration is the largest change to the design.** Its gate wants one repository at L2 and L3. L2 would be the
registration of Crew's MCP server, and that needs a token and a path on the machine. It stays with the installer, so
the gate becomes L3 alone (§7, question 1).

## 3. The package

The wiring of an adapter for a harness is a **package**: a directory beside `adapter.toml`, named after the harness,
with its own file `wiring.toml`.

```
adapters/thinktank/adapter.toml                  the text, as today
adapters/thinktank/claude-code/wiring.toml       the package
adapters/thinktank/claude-code/package.sig       its signature (§6)
adapters/thinktank/claude-code/hooks/…
adapters/thinktank/claude-code/skills/thinktank-extract/…
```

```toml
format = 0
name = "thinktank"
version = "1.15.2"
files = [
  "hooks/thinktank-before-tool.sh",
  "hooks/thinktank-briefing.sh",
  "hooks/thinktank-common.sh",
  "hooks/thinktank-context.sh",
  "skills/thinktank-extract/SKILL.md",
  "skills/thinktank-extract/sections.py",
]
generates = [".claude/thinktank-briefing.md", "CLAUDE.local.md"]
machine = "thinktank's installer has to have run once for this repository."

[[hook]]
event = "SessionStart"
matcher = "startup|resume|clear"
run = "hooks/thinktank-briefing.sh"
timeout = 20
```

| Key | Meaning |
|---|---|
| `name` | the `name` in `adapter.toml`; another one is an error |
| `version` | the version of the package, a semantic version of its own; for thinktank the one that thinktank published, filled up with `.0` if it has fewer than three numbers |
| `files` | every file of the package except `wiring.toml` and `package.sig`; only `hooks/<file>` and `skills/<skill>/<path>` |
| `generates` | files that the hooks write into the repository and that must not be committed; optional. Since `v0.6.0` a path can end with `*.tmp` ([plan 07](07-GENERATED-PATTERNS.md)) |
| `machine` | one line about what a machine needs besides; optional; `upgrade` prints it |
| `hook.event` | `SessionStart`, `UserPromptSubmit` or `PreToolUse`; the list grows when a package needs more |
| `hook.matcher` | as in Claude Code; optional |
| `hook.run` | one of `files`, below `hooks/`; it is run by `bash` |
| `hook.timeout` | seconds, from 1 to 60; required, because a hook makes the user wait |

- **Why a file of its own:** a change to the text in `adapter.toml` then needs no new signature. And `v0.3.0` accepts an
  adapter with such a directory (tried), so nobody has to update who does not use wiring.
- **`<name>` in this plan is always the adapter's own `name`,** not the one that a binding gives it. The directory in
  the repository, the key in the manifest and the signed text all use it.
- **The files are copied byte for byte.** Nothing is substituted in them. What differs between repositories comes from
  the machine, as today.
- **A skill needs a `SKILL.md`.** Its header can define hooks. So a skill is a program too, and everything here about
  hooks is true for it.
- **A path in `files`** has only letters, digits, `.`, `-`, `_` and `/`. No part of it starts with a dot. A file below
  `hooks/` cannot be named `wiring.toml` or `package.sig`, in any spelling of upper and lower case, because Bahamas
  puts its own files with these names beside it (§5). Two paths that differ only in upper and lower case are an error.
- **Names that Windows reserves for a device are errors,** as the name of a package and as a part of a path in `files`
  or `generates`: `con`, `prn`, `aux`, `nul`, `com1` to `com9`, `lpt1` to `lpt9`, in any case and with any extension.
  Such a package could not be checked out on Windows. Added on 2026-12-30 (owner), before the first package is signed.
- **`adapter check` tests all of this** for each package that it finds. It also tests that each file exists, is text
  with LF line ends and is no link, and that the directory has no other file. It runs nothing.

## 4. The manifest and the lock

```toml
targets = ["claude-md"]
wiring = ["claude-code"]

[signers]
thinktank = "ssh-ed25519 AAAA…"
```

- **`wiring` is a new, optional key.** It names the harnesses for which Bahamas writes the packages. It takes the
  packages of all adapters that at least one row in the binding's `[bind]` names. If there is none for a harness, that
  is an error.
- **`[signers]`** has one key for each package that is used (§6). A package without one, and one without a package, are
  errors.
- **Without `wiring`, packages are not read,** no signature is needed, and `[signers]` is an error. The lock is byte for
  byte the same as today. This is the case for cyber.
- **The form with the arguments of P1** has no manifest and therefore no wiring. It never reads a package.
- **The lock repeats `wiring`,** like the other values of the manifest, and gets a section `[packages]` with the digest
  of the signed text of each (§6). `[adapters]` stays the digest of `adapter.toml` alone.
- **Only `upgrade` takes a change of `wiring`,** because it changes what is read from the source. So turning it on also
  brings the newest version of the process. For `sync` and
  `check` it counts like a change of `binding` in P2a, §6. `[signers]` is not repeated in the lock. Every command
  reads it from the manifest.
- **`[outputs]` names each file** that belongs to Bahamas alone, with the digest of its bytes. `.claude/settings.json`
  is not in it, because its entries follow from `wiring.toml` (§5).
- **A level is not written down.** A repository is at L3 if its knowledge adapter has a package and `wiring` names the
  harness. `upgrade` and `check` say what is wired. A number in the manifest would be a second statement that can be
  wrong.
- The formats stay at 0. A repository with `wiring` needs `v0.4.0` on each machine and in its CI, because older versions
  report an unknown key.

## 5. What is written

| File | Belongs to Bahamas |
|---|---|
| `.claude/hooks/<name>/` with the hooks, `wiring.toml` and `package.sig` | the whole directory |
| `.claude/skills/<skill>/` | the whole directory |
| `.claude/settings.json` | only its own entries under `hooks` |
| `.gitignore` | nothing; each path in `generates` has to be there as a line of its own, also with `/` in front |

**The directories.** Each also gets a `.gitattributes` with `* text eol=lf`, because `bash` cannot run a script with
CRLF. Its first line says that Bahamas wrote it. That line marks the directory as Bahamas's.

- A file in it that does not belong there is a finding. As in P2a, nothing is deleted.
- **If the directory exists without that mark, `upgrade` and `sync` stop** and name it. It can be somebody else's.
- **`wiring.toml` and `package.sig` are there so that `check --digests-only` can do the same as the full check** for
  everything in this section, without the source.
- **A symbolic link on the way to any of these files, or as one of them, is an error.** For the outputs of P1 a link
  inside the repository is allowed, but here it would hide what a directory contains.
- The place fits thinktank's hooks: from `hooks/thinktank/` they find the helper of their skill (tried).

**The shared file.** Claude Code has no file only for hooks, so Bahamas's entries stand beside those of others. An entry
looks like this:

```json
{ "type": "command", "shell": "bash", "timeout": 20,
  "command": "bash \"$CLAUDE_PROJECT_DIR\"/.claude/hooks/thinktank/thinktank-briefing.sh # bahamas" }
```

- **An entry is Bahamas's if its command ends with `# bahamas`** and starts with
  `bash "$CLAUDE_PROJECT_DIR"/.claude/hooks/`. That also finds an entry whose directory is gone.
- **`sync` and `upgrade` remove all entries of Bahamas and add the current ones,** each in a group of its own at the
  end of the event's list, packages in the order of their names. If the entries are current by the rule for `check`,
  the file is left alone. If a group also has an entry of somebody else, that one stays with its group. Groups and
  lists that become empty go.
- **For `check`** the groups with entries of Bahamas have to be exactly the ones that `wiring.toml` stands for, in the
  same order. Groups of others may stand between or after them. An entry of somebody else in a group with one of
  Bahamas's is a finding.
- **Everything else keeps its text and its order.** Only white space can change, because the file is written with an
  indentation of two spaces.
- With `bash` in front, a lost executable bit does not matter.
- If the file is not strict JSON, or has a key twice, the command stops and writes nothing.
- **Hooks of others are not judged.** `upgrade` lists them and `check` says how many there are.
- **`"disableAllHooks": true` in the file is a finding,** because then nothing of the wiring runs.

**In addition to the table in P2a, §6.** With `--digests-only`, `check` gives the same result unless the last column
says something else.

| Situation | `upgrade`, `sync` | `check` | only with `--digests-only` |
|---|---|---|---|
| `wiring` differs between manifest and lock | `upgrade` takes the manifest's; `sync` stops, names `upgrade` | 1, names `upgrade` | |
| A package or a key in `[signers]` is missing or too many (§4) | stops | stops | |
| A package in the source has no signature, or one that does not fit (§6) | stops | stops | not found |
| The signature in the repository does not fit the files there | writes them | 1 | |
| A file is missing or has other bytes | writes it | 1 | |
| A file too many in a directory of Bahamas | 1, names it | 1 | |
| Entries in `settings.json` are not the current ones | writes them | 1 | |
| `settings.json` cannot be read | stops | stops | |
| `disableAllHooks` | 1 | 1 | |
| A path of `generates` is missing in `.gitignore` | 1, names the line | 1 | |
| Git ignores a file that was written | 1, names it | not tested | |
| A directory or entry of a package or skill that is no longer used | removes the entries; 1, names the directory | 1 | |
| Two packages have the same name or bring the same skill | stops | stops | not found |
| A directory exists without the mark, or a link is in the way | stops | stops | |

For the ignored files, `upgrade` and `sync` ask `git check-ignore`, if the target is a Git repository. The rules of
P2a for running `git` apply.

**Moving from the installer's files.** Where thinktank's installer has run, as in backer, it has written hooks,
settings and skill into the checkout and five lines into `.gitignore`, among them `.claude/settings.json` and the
directory of the skill. Before the first `upgrade` with wiring, somebody has to

1. move private settings from `.claude/settings.json` to `.claude/settings.local.json`. **Everybody with a checkout
   has to do that before the next pull,** because Git overwrites an ignored file without a word when a branch brings
   it (tried);
2. remove the installer's hooks, their entries and its skill directory, or the hooks run twice and `upgrade` stops at
   the directory without a mark;
3. remove the lines for settings, hooks and skill from `.gitignore`. The two for `generates` stay.

The pilot has none of these files. For backer this is part of its own ticket.

## 6. Signatures

**What they are for.** The digests in the lock show that a repository has what its source had. They do not show who
put it there. Whoever can push to the process repository, for example with a stolen token, can put a program on every
developer's machine at the next `upgrade`. A reviewer sees a long script change and may trust it.

**Proposed: a person signs each package with an SSH key that only a person can use.**

1. `bahamas adapter digest DIR` prints a short text for the package of one harness, which `--harness` names if there
   are several: a line with the format, a line with name, version and harness, and a line with SHA-256 and path of
   `wiring.toml` and each file, sorted by path. It stops if `adapter check` finds a defect, such as CRLF. With
   `--signer KEY`, `adapter check` also verifies the signature.
2. The signer signs that text with `ssh-keygen -Y sign -n bahamas-package`. The result is `package.sig`.
3. The repository that uses the package names the key in `[signers]` of its manifest, under the name of the adapter. The
   name in the signed text has to be the same.
4. `upgrade`, `sync` and `check` build the text themselves and verify the signature. `check --digests-only` does so
   with the files in the repository. **Public CI then finds a changed script before the merge,** even if its digest in
   the lock was changed with it.

**How a package is signed,** so that the signature is worth something:

1. A pull request in the process repository brings the new files, and its CI prints the text to sign. For thinktank a
   script takes the files from thinktank's published version and compares their digest with the published one.
2. The owner looks at the change, makes a fresh clone of that commit, runs `adapter digest` there with a released
   `bahamas`, compares the text with the one in CI, and signs.
3. `package.sig` is not secret. An agent can add it to the pull request. CI runs
   `bahamas adapter check DIR --signer KEY` and is red until the signature is there, so an unsigned package does not get
   to `main` by mistake.

**What it costs:** those steps for every new version of the hooks or the skill. A change to the text of an adapter costs
nothing.

**What it does not show.** A signature shows that the owner's key was used for these bytes. It does not show that
somebody has read them. An agent on the owner's machine cannot sign, but it could change what the owner is about to
sign, or the programs used for it:

- A clone that differs from the pull request shows in the comparison with CI.
- A pull request that differs from what thinktank published shows if the owner compares the digests of its files with
  the published ones. A harmful change in the publication itself only shows to somebody who reads it.
- Changed programs on the owner's machine do not show.

**Why the key is in the manifest and not in the binding,** as the design has it: the binding is in the same repository
as the package, so whoever can change one can change the other. The manifest is in the repository that takes the risk,
`upgrade` never writes it, and Nassau's process already asks reviewers to look at each change of it. This separation
is only as good as the protection of that repository: a token that can write to both can change both. The price is
that a new key means a pull request in each repository, with key and lock together.

| | SSH key | minisign | Keyless (Sigstore) |
|---|---|---|---|
| Who can sign | whoever has the key and its passphrase | the same | the release workflow; so whoever can change it |
| Tied to the code host | no | no | yes. Its public service accepts GitHub, GitLab and some CI services, but no Forgejo, so it would end with the move to OpenCommit |
| Tool to sign | `ssh-keygen`, which developers have | an extra program | an extra program |
| In Bahamas | the standard library is enough (tried) | probably one more dependency, for its hash | 19 direct dependencies; Bahamas has one |
| A lost key | the manifests name another one | the same | does not exist |

- **The key** is an `ssh-ed25519` key only for this purpose, with a passphrase and never loaded into `ssh-agent`.
  Otherwise an agent session on the same machine could sign.
- **Where the private key is:** in a directory of its own in the owner's home, readable only by the owner, outside of
  every repository and also outside of `~/.ssh`, because some desktops load the keys there into their agent by
  themselves. The passphrase is not saved in the desktop's keyring. A copy of the key is kept offline, apart from its
  passphrase.
- **Keys on a hardware token** (`sk-ssh-ed25519`) have another format and can be added later.
- **Only packages need a signature.** Compiled text is read in the pull request.
- **The releases:** the workflow makes a draft instead of publishing. The owner builds the tag again with
  `release/build.sh`, compares the checksums, signs `SHA256SUMS` with the same key under the namespace
  `bahamas-release`, adds the signature and publishes. The draft makes this possible even if published releases cannot
  be changed. The public key stands in this repository and in the notes of each release. From then on a release is no
  longer marked as a pre-release.

**What a signature does not find:**

- **An older signed package.** `upgrade` names an older version, as it does for a process.
- **A pull request that changes the key in the manifest** together with everything else, or that removes `wiring` and
  the marks, so that the scripts look like somebody else's. The reviewer has to see that.
- **Programs beside Bahamas's:** another hook, skill, subagent or `.mcp.json`. `check` only counts the other hooks.

## 7. MCP configuration stays with the installer

Claude Code reads servers from `.mcp.json`. Two forms would be possible for Crew and thinktank, and neither is good
enough today:

- **The installed servers** need tokens and paths of the machine. As variables in `.mcp.json` they are passed on as
  text if they are not set. The installer's registration would win over the file anyway, because Claude Code prefers a
  server that is registered for the user and the project.
- **thinktank's remote endpoint** needs neither: the file has only an address, and the user signs in with a browser.
  That is the right form for a file that is checked in. But `cru_import_facts`, which the skill needs, does not exist
  there, the ticket tools are off unless a deployment turns them on, and it names the search differently than the
  adapter does.

So nothing would use the feature now. **It gets its own short plan when a server needs neither a secret nor a path,**
which for Nassau means that the remote endpoint can do all that the skill and the process need. That also answers what
happens if a token is missing: Bahamas never writes a reference to one.

**A later idea of the owner** (2026-12-29): presets for the MCP configuration for each site of an organisation, which
may differ by network and by level of confidentiality. Confidential values stay on the machine. This is not part of
P2c.

**L2 then means:** the process text names the tracker's tools, and each machine has them. Bahamas checks the first
part. The design's table of levels says so in future.

## 8. Other harnesses

- **Cursor** (now Grok Build) loads the hooks in `.claude/settings.json` and the skills in `.claude/skills/` by
  default, and runs every hook that it finds. So the wiring for Claude Code also serves it, and writing its own files
  besides would run hooks twice. Whether thinktank's hooks work there is not tried.
- **Codex** skips a new or changed hook until each user has reviewed it. That is its decision about safety and Bahamas
  does not go around it. A part for Codex comes when a repository needs one; a package for another harness is another
  directory beside `adapter.toml`.

## 9. Roles and subagents

STU-25 is answered in P2a, §9: the process says what a role needs, Bahamas would say what reaches a subagent in each
harness, and Nassau's process already has the text that works everywhere, because the coordinator hands over the
briefing and records the findings. **P2c builds nothing for it.** The test with Vibe stays in STU-25 and holds up
nothing here.

## 10. Safety

- **A hook of a branch runs when somebody starts a session in it.** `claude -p` does not even ask for trust; tried on
  2026-12-29. That is true today for any repository with a `.claude/settings.json`. P2c makes it normal for Nassau's
  repositories to have one, so a change below `.claude/` in a pull request needs a look before anyone checks out the
  branch. The process should say so (step 8).
- **The rules of P2a, §5, stay:** nothing is read or written outside of the repository or in `.git`, also not through a
  symbolic link, and Bahamas executes nothing from a package. §5 is stricter about links.
- **`generates` keeps knowledge out of public repositories.** A briefing contains what thinktank knows, and one
  `git add -A` would publish it.
- **A session that starts in a subdirectory gets no project hooks;** tried on 2026-12-29. The documentation says to
  start in the root.

## 11. Questions for the owner

**All four were answered with yes on 2026-12-29.**

1. **Does MCP configuration stay with the installer, so that the gate is L3 alone (§7)?** Recommended: yes.
   Otherwise Crew's remote endpoint has to be completed first, in cyber.
2. **Signing: do you hold an SSH key for it, and does each repository name that key in its manifest (§6)?** Recommended:
   yes. It costs you the steps in §6 for each new version of the hooks or the skill, and for each release a build and a
   signature by hand. Text changes to adapters cost nothing. The alternative without that work is to go on with digests
   alone in private repositories, and no wiring in public ones.
3. **May public repositories have the wiring, once it is signed?** Recommended: yes, beginning with backer after this
   phase. thinktank's server already gives the same files to everybody. nassau-studio stays without, as the design says.
4. **Is `nassau-process` the pilot?** Recommended: yes. It is private and uses Crew and thinktank. It has no
   `CLAUDE.md` and no manifest yet, so it gets L1 in the same step. Two things are different there than elsewhere:
   package and manifest are in the same repository, so the pilot does not test the separation in §6, and each new
   package needs two pull requests, one for the package and one for `upgrade`.

## 12. Steps

One ticket and one PR each, reviewed until GREEN, each after the one before it unless noted.

| # | Step | Repository | Done when |
|---|---|---|---|
| 1 | The package: format, `adapter check`, `adapter digest` | studio | each key has a test for an accepted and a rejected value; each rule of §3, also the one about the two reserved names, has a test that fails without it; an example adapter has a package; `v0.3.0` accepts that adapter |
| 2 | Verifying a signature, and `adapter check --signer` | studio | no signature, another key, another namespace, a changed file, name, version or harness, and a package signed for another adapter are each refused; a signature made by the real `ssh-keygen` is accepted |
| 3 | `wiring`, `[signers]` and `[packages]` in manifest and lock; `upgrade`, `sync`, `check` | studio | each rule of §4 and §5, each row of its table in each form in which it can occur, the rule about links, and the output of the `machine` line have a test; `--digests-only` finds a script and an entry that were changed, also with their digests in the lock; entries of others keep text and order; an error leaves every file as it was; a script that a person starts shows a real session running the example's hook in a fresh clone and in a worktree |
| 4 | Documentation and release `v0.4.0` | studio | the reference and `writing-an-adapter.md` describe packages and signing; `release.yml` makes a draft and `docs/releasing.md` says how it is signed; the places in §13 that wait for the release are changed; the owner has the key, pushed the tag, and signed and published the release; somebody other than the author has verified it by the instructions |
| 5 | thinktank's package | process | CI uses `v0.4.0`, prints the text to sign and is red without a signature by the owner's key; a script takes the files from thinktank's published version and tests its digest; the owner has signed; the compiled text is unchanged; the full check in cyber and backer is still green after an `upgrade` there, tried on copies |
| 6 | The pilot | process | the CYB ticket below is done; `CLAUDE.md`, manifest and lock, with wiring; the full check runs in CI; a hand edit of a script, of an entry and of the lock each turn it red; a session in a fresh clone and one in a worktree get the briefing |
| 7 | One new version of the package | process | it came through the script, a signature and `upgrade`, and a session uses it. If thinktank publishes nothing new in time, a small version made for this counts |
| 8 | The process asks reviewers to look at changes below `.claude/` before they check out a branch (§10) | process | a new minor version of the process is on `main` |

Step 8 depends on none of the others. **P2c's gate** is steps 6 and 7.

**What cyber has to do** (CYB, the owner files; the coordinator writes the texts):

- **Before step 6:** if `.bahamas.lock` names the package, the installer leaves hooks, settings and skill in the project
  alone, only sets up the machine, and names old files of its own that are still there. Today it would put its version
  file into the skill's directory, which `check` would then report.
- **Useful, but nothing waits for it:** the hook at the start of a session says in one line that this machine is not set
  up yet. Today it says nothing, so with checked-in hooks nobody would notice.

**After P2c:** backer gets the wiring if question 3 is answered with yes, by a BAK ticket with the move in §5 and
`v0.4.0` in its CI. cyber's CI can stay at `v0.3.0`.

## 13. Changes to the design

**In the same PR**, in `01-PROCESS-STUDIO.md`: what L2 means (§4), who names the signer and what is signed (§6.4), and
the row of P2c (§7).

**With the approval**, also in the same PR: §6.4, Q8 and the line about signing in §10 name the decision about key
holder and mechanism. They said that it was open.

**With `v0.4.0`** (step 4): §6.4 and `docs/releasing.md` say that releases are pre-releases until they are signed.

## 14. Risks

- **`settings.json` is a file of others.** A mistake there breaks more than Bahamas. So everything else in it is
  compared before and after, and the command stops if anything but white space would change.
- **The key gets lost or its use becomes a habit.** A second copy covers the first. Against the second only helps that a
  signature is rarely needed: for a new version of the hooks or of Bahamas.
- **Harnesses change.** What §5 assumes was tried with Claude Code 2.1.358. Step 3 keeps that trial as a script, to be
  run again by hand before a release.
- **Large diffs.** One of the scripts has 63 kB. Reviewers will not read it in each repository, which is why the
  signature matters.

## 15. Not verified

- How the hooks behave on Windows. thinktank's hooks already need Git Bash there. `"shell": "bash"` in the entry is
  meant to make a missing one fail visibly instead of running in PowerShell.
- Whether thinktank's hooks run in Cursor through its import of Claude Code's settings.
- What Claude Code calls "the same handler". The documentation says that it runs once if two settings files have it,
  and a trial with two identical entries confirmed that.
- Whether the public service of Sigstore will accept Forgejo later. Its configuration was read on 2026-12-29.

## 16. Review log

- 2026-12-29: drafted.
- 2026-12-29: Fable round 1: NOT GREEN, 9 required changes, all applied. The largest: the wiring is a package with a
  file of its own, so text changes need no signature and older versions of Bahamas keep working; that file and the
  signature are checked in, so `--digests-only` can test everything; the entries in `settings.json` carry a mark; how
  to move away from the installer's files, how to sign and what a signature does not show are written down. Most
  optional points are applied too. Not applied: comparing `[signers]` with the base branch in CI, which can come with
  backer's ticket.
- 2026-12-29: Fable round 2: NOT GREEN, 1 required change, applied: a file of a package cannot have the name of one of
  Bahamas's own files. The six optional points are applied too.
- 2026-12-29: Fable round 3: GREEN. Its optional point about upper and lower case (§3) is applied.
- 2026-12-29: approved by the owner. The answers (§11), where the private key is kept (§6) and the idea of presets
  (§7) are added. Not reviewed again.
- 2026-12-30: the owner approved one more rule for §3, about names that Windows reserves (STU-59).
- 2026-12-31: P2c's gate is met. `nassau-process` has its hooks and its skill through Bahamas (step 6), and one new
  version of thinktank's package went through the script, the owner's signature and `upgrade`, and was used by a session
  (step 7). The hand edits of step 6 were shown with the command that CI runs, and not by red runs in CI.
