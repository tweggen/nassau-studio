# P2c: wiring

**Status:** draft of 2026-12-29, not approved. The questions for the owner are in §11.
**Ticket:** STU-33. **Written against:** `f2e42e6` of this repository.
**Implements:** phase P2c of [`01-PROCESS-STUDIO.md`](01-PROCESS-STUDIO.md) (§7), called "the design" below, in a smaller
cut (§2). A bare § means a section of this plan. "P2a" is [`03-P2A-MANIFEST.md`](03-P2A-MANIFEST.md); its §9 is where this
plan starts.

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

## 3. The adapter: a package with wiring

An adapter may have a part for a harness. Its files stand beside `adapter.toml`:

```toml
[wiring.claude-code]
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

[[wiring.claude-code.hook]]
event = "SessionStart"
matcher = "startup|resume|clear"
run = "hooks/thinktank-briefing.sh"
timeout = 20
```

| Key | Meaning |
|---|---|
| `files` | every file of the package, in the directory `claude-code/` of the adapter; only `hooks/<file>` and `skills/<skill>/<path>` |
| `hook.event` | `SessionStart`, `UserPromptSubmit` or `PreToolUse`; the list grows when an adapter needs more |
| `hook.matcher` | as in Claude Code; optional |
| `hook.run` | one of `files`, below `hooks/`; it is run by `bash` |
| `hook.timeout` | seconds, from 1 to 60; required, because a hook makes the user wait |
| `generates` | files that the hooks write into the repository and that must not be committed; optional |
| `machine` | one line about what a machine needs besides; optional; `upgrade` prints it |

- **The files are copied byte for byte.** Nothing is substituted in them. What differs between repositories comes from
  the machine, as today.
- **A skill needs a `SKILL.md`.** Its header can define hooks and its text can run commands. So a skill is a program
  too, and everything here about hooks is true for it.
- **`adapter check` tests all of this.** It also tests that each file exists and is text with LF line ends, and that
  `claude-code/` has no file that `files` does not name. It runs nothing.

## 4. The manifest and the lock

```toml
targets = ["claude-md"]
wiring = ["claude-code"]
```

- **`wiring` is a new, optional key.** It names the harnesses for which Bahamas writes the wiring of every adapter that
  the binding uses. Without it, everything is as today, and the lock of a repository without wiring does not change.
- **A level is not written down.** A repository is at L3 if it has `wiring` and its knowledge adapter has a part for
  that harness. `upgrade` and `check` name what is wired. A number in the manifest would be a second statement that
  can be wrong.
- **The lock's digest of an adapter** covers the files that were read, as P2a says. With wiring these are
  `adapter.toml` and `files`.
- **`[outputs]` names each file**, and `.claude/settings.json` with the digest of Bahamas's part of it (§5).
- The formats stay at 0.

## 5. What is written

| File | Belongs to Bahamas |
|---|---|
| `.claude/hooks/<adapter>/` | the whole directory |
| `.claude/skills/<skill>/` | the whole directory |
| `.claude/settings.json` | only its own entries under `hooks` |
| `.gitignore` | nothing; one line per file in `generates` has to be there |

**The directories.** Each gets a `.gitattributes` with `* text eol=lf`, because `bash` cannot run a script with CRLF.
Its first line says that Bahamas wrote it, and that line also marks the directory as Bahamas's.

- A file in it that does not belong there is a finding. As in P2a, nothing is deleted.
- **If the directory exists without that mark, `sync` and `upgrade` stop.** It can be a skill of somebody else.
- The place fits what exists: thinktank's hooks look for the skill's helper two levels up when they stand in
  `hooks/thinktank/`, and the user-level copies stand down when a project's settings name the same script.

**The shared file.** Claude Code has no file only for hooks, so Bahamas's entries stand beside those of others.

- **Bahamas's entries are those whose command names a directory `.claude/hooks/<adapter>/` that is its own.** No mark
  in the file is needed.
- `sync` removes its entries and adds the current ones, one group for each hook, at the end of the event's list.
  Everything else keeps its value and its order. The file is written again with an indentation of two spaces, so the
  first time can change white space elsewhere in it.
- The command is `bash "$CLAUDE_PROJECT_DIR"/.claude/hooks/<adapter>/<file>`. With `bash` in front, a lost executable
  bit does not matter.
- If the file is not strict JSON, or has a key twice, the command stops and writes nothing.
- **Hooks of others are not judged**, but `check` says how many there are.
- **`"disableAllHooks": true` in the file is a finding,** because then nothing of the wiring runs.

**In addition to the table in P2a, §6:**

| Situation | `upgrade`, `sync` | `check` | `check --digests-only` |
|---|---|---|---|
| A file is missing or was edited, or has CRLF | writes it | 1 | 1 |
| A file too many in a directory of Bahamas | 1, names it | 1 | 1 |
| Bahamas's entries in `settings.json` differ, are missing or are too many | writes them | 1 | 1 |
| `settings.json` cannot be read as strict JSON | stops | stops | stops |
| `disableAllHooks` | 1 | 1 | 1 |
| A line for `generates` is missing in `.gitignore` | 1, names the line | 1 | 1 |
| Git ignores a file that was written | 1, names it | – | – |
| The wiring of an adapter or skill that is no longer used is still there | removes its entries; 1, names the directory | 1 | 1 |
| Two adapters bring the same skill, or have the same name | stops | stops | not found |

The row about ignored files matters at once: the installer has put `.claude/settings.json` into the `.gitignore` of
nassau-studio and backer. Without it, `check` would be green on the machine and the files would never be committed.

## 6. Signatures

**What they are for.** The digests in the lock show that a repository has what its source had. They do not show who
put it there. Whoever can push to the process repository, with a stolen token or as an agent on the owner's machine,
can put a program on every developer's machine at the next `upgrade`. A reviewer sees a long script change and may
trust it.

**Proposed: the publisher signs each package with an SSH key that only a person can use.**

1. `bahamas adapter digest DIR` prints a short text: the name and version of the adapter, and the path and SHA-256 of
   `adapter.toml` and each file.
2. The publisher signs that text with `ssh-keygen -Y sign -n bahamas-package` and puts it beside the adapter as
   `package.sig`.
3. The repository that uses the package names the key in its manifest:

   ```toml
   [signers]
   thinktank = "ssh-ed25519 AAAA…"
   ```

4. `upgrade`, `sync` and `check` stop if a package with wiring has no signature by that key. The lock gets a section
   `[packages.<adapter>]` with everything that was signed (version, paths and digests) and the signature itself. So
   **`check --digests-only` tests it too, without the source.** Public CI then finds a changed script before the
   merge, even if its digests in the lock were changed with it. The key is only in the manifest, and every form of
   `check` reads it there.

**Why the manifest and not the binding,** as the design has it: the binding is in the same repository as the package.
Whoever can change one can change the other. The manifest is in the repository that takes the risk, `upgrade` never
writes it, and Nassau's process already asks reviewers to look at each change of it. The price: a new key means one
pull request in each repository.

| | SSH key | minisign | Keyless (Sigstore) |
|---|---|---|---|
| Who can sign | whoever has the key and its passphrase | the same | the release workflow; so whoever can change it |
| Tied to the code host | no | no | yes. Its public service lists GitHub and GitLab as issuers, but no Forgejo, so it would end with the move to OpenCommit |
| Tool to sign | `ssh-keygen`, which developers have | an extra program | an extra program |
| In Bahamas | the standard library is enough; tried on 2026-12-29 | one more package for its hash | about 20 direct dependencies; Bahamas has one |
| Revoking a key | the manifest names another one | the same | not needed |

- **The key** is an `ssh-ed25519` key only for this purpose, with a passphrase and not loaded into `ssh-agent`.
  Otherwise an agent session on the same machine could sign. A copy is kept offline. Keys on a hardware token
  (`sk-ssh-ed25519`) have another format and can be added later.
- **Only packages with wiring need a signature.** Compiled text is read in the pull request.
- **The releases:** the owner builds the tag again with `release/build.sh`, compares the checksums, signs `SHA256SUMS`
  with the same key under the namespace `bahamas-release` and adds the signature to the release. The public key stands
  in this repository. Each release needs that step by hand. In return, a taken-over workflow cannot publish something
  that looks signed.

**What a signature does not find:**

- **An older signed package.** `upgrade` names an older version, as it does for a process.
- **Entries in `settings.json` that run a signed script at another event**, with `--digests-only`. The full check finds
  them.
- **A pull request that changes the key in the manifest** together with everything else. The reviewer has to find that.
- **A hook that somebody adds beside Bahamas's.** That is in the diff, and `check` counts it.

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

**L2 then means:** the process text names the tracker's tools, and each machine has them. Bahamas checks the first
part. The design's table of levels says so in future.

## 8. Other harnesses

- **Cursor** (now Grok Build) loads the hooks in `.claude/settings.json` and the skills in `.claude/skills/` by
  default, and runs every hook that it finds. So the wiring for Claude Code also serves it, and writing its own files
  besides would run hooks twice. Whether thinktank's hooks work there is not tried.
- **Codex** skips a new or changed hook until each user has reviewed it. That is its decision about safety and Bahamas
  does not go around it. A part for Codex comes when a repository needs one; `wiring` and `[wiring.<harness>]` have
  room for it.

## 9. Roles and subagents

STU-25 is answered in P2a, §9: the process says what a role needs, Bahamas would say what reaches a subagent in each
harness, and Nassau's process already has the text that works everywhere, because the coordinator hands over the
briefing and records the findings. **P2c builds nothing for it.** The test with Vibe stays in STU-25 and holds up
nothing here.

## 10. Safety

- **A hook of a branch runs when somebody starts a session in it.** `claude -p` does not even ask for trust; tried on
  2026-12-29. That is true today for any repository with a `.claude/settings.json`. P2c makes it normal for Nassau's
  repositories to have one, so a change below `.claude/` in a pull request needs a look before anyone checks out the
  branch. The next version of the process should say so.
- **All rules of P2a, §5, stay:** nothing is written or read through a symbolic link, and nothing from a package is
  executed by Bahamas.
- **`generates` keeps knowledge out of public repositories.** A briefing contains what thinktank knows, and one `git
  add -A` would publish it.
- **A session that starts in a subdirectory gets no project hooks;** tried on 2026-12-29. The documentation says to
  start in the root.

## 11. Questions for the owner

1. **Does MCP configuration stay with the installer, so that the gate is L3 alone (§7)?** Recommended: yes.
   Otherwise Crew's remote endpoint has to be completed first, in cyber.
2. **Signing: do you hold an SSH key for it, and does each repository name that key in its manifest (§6)?**
   Recommended: yes. It costs you one command for each new version of the hooks and one for each release. The
   alternative without that work is to go on with digests alone in private repositories, and no wiring in public ones.
3. **May public repositories have the wiring, once it is signed?** Recommended: yes, beginning with backer after this
   phase. thinktank's server already gives the same files to everybody. nassau-studio stays without, as the design says.
4. **Is `nassau-process` the pilot?** Recommended: yes. It is private and uses Crew and thinktank. It has no
   `CLAUDE.md` and no manifest yet, so it gets L1 in the same step.

## 12. Steps

One ticket and one PR each, reviewed until GREEN, each after the one before it unless noted.

| # | Step | Repository | Done when |
|---|---|---|---|
| 1 | The wiring part of the adapter format, and `adapter check` | studio | each key has a test for an accepted and a rejected value; each rule of §3 has a test that fails without it; the reference and an example adapter have it |
| 2 | `wiring` in manifest and lock; `upgrade`, `sync`, `check` | studio | each row of §5 has a test in each form in which it can occur; entries of others in `settings.json` keep value and order; an error leaves every file as it was; the lock of a repository without `wiring` stays byte for byte the same; a real session runs a hook of the example adapter in a fresh clone and in a worktree |
| 3 | Signatures: `adapter digest`, `[signers]`, the test in all commands | studio | an unsigned package, another key, another namespace, a changed file, a changed name and a changed version are each refused; `--digests-only` finds a script that was changed with its digest; a signature by the real `ssh-keygen` is accepted |
| 4 | Documentation and release `v0.4.0` | studio | the reference and `writing-an-adapter.md` describe wiring and signing; the owner has the key, has pushed the tag and has signed the checksums; the instructions to verify them were followed by somebody else than their author |
| 5 | The package of thinktank | process | a script takes the files from thinktank's published version and tests its digest; `adapter check` is green; the owner has signed; the compiled text is unchanged |
| 6 | The pilot | process | `CLAUDE.md`, manifest and lock, with wiring; the full check runs in CI; a hand edit of a script, of an entry and of the lock each turn it red; a session in a fresh clone and one in a worktree get the briefing |
| 7 | One new version of the package | process | a new version of thinktank's hooks came through the script, a signature and `upgrade`, and a session uses it |

**P2c's gate** is steps 6 and 7.

**What cyber has to do** (CYB, the owner files; the coordinator writes the texts):

- **Before step 6:** the installer leaves the files in the project alone if `.bahamas.lock` names them, and only sets
  up the machine. Today it would put its version file into the skill's directory, which `check` would then report.
- **Useful, but nothing waits for it:** the hook at the start of a session says in one line that this machine is not set
  up yet. Today it says nothing, so with checked-in hooks nobody would notice.

## 13. Changes to the design

In the same PR, in `01-PROCESS-STUDIO.md`: the levels L2 and L3 (§4), who names the signer and what is signed (§6.4),
and the row of P2c (§7).

## 14. Risks

- **`settings.json` is a file of others.** A mistake there breaks more than Bahamas. So other entries are compared
  before and after writing, and the command stops if one would change.
- **The key gets lost or its use becomes a habit.** A second copy covers the first. Against the second only helps that a
  signature is rarely needed: for a new version of the hooks or of Bahamas.
- **Harnesses change.** What §5 assumes was tried with Claude Code 2.1.358. Step 2 keeps that trial as a script, to be
  run again by hand before a release.
- **Large diffs.** One of the scripts has 63 kB. Reviewers will not read it in each repository, which is why the
  signature matters.

## 15. Not verified

- How the hooks behave on Windows. `bash` is Git Bash there, which thinktank's hooks need already.
- Whether thinktank's hooks run in Cursor through its import of Claude Code's settings.
- What Claude Code calls "the same handler". The documentation says that it runs once if two settings files have it,
  and a trial with two identical entries confirmed that.
- Whether the public service of Sigstore will accept Forgejo later. Its configuration was read on 2026-12-29.

## 16. Review log

- 2026-12-29: drafted.
