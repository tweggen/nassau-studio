# Files of hooks whose names nobody knows in advance

**Status:** approved by the owner on 2027-01-02, with the recommended answers to all three questions of §6.
Complete since 2027-01-02 (§5).
**Ticket:** STU-74. **Written against:** `37bb309` of this repository.
**Changes:** the key `generates` of a package, as described in [`05-P2C-WIRING.md`](05-P2C-WIRING.md) §3 and in
[`adapters.md`](../reference/adapters.md). A bare § means a section of this plan.

---

## 1. The problem

A careful hook writes a file in two steps: first a temporary file beside it with a random name, then it renames that file.
So nobody ever reads half a file, and nobody can prepare a link with the right name. thinktank's hook does this for its
briefing since 1.17.0, with names such as `.claude/.thinktank-k3x9q2.tmp`.

If the hook is killed between the two steps, the temporary file stays. It can contain what thinktank knows, and `git
status` offers it for a commit. Bahamas is there to prevent exactly this: a package names in `generates` what its hooks
write, and `check` asks for a line in `.gitignore` for each name. But `generates` takes only exact names, so the package
cannot name this file. `check` then says that everything is in order.

Today a person has to know about it and add the line. `nassau-process` has it, with a comment that Bahamas cannot ask for
it yet. backer and Karawan would be next.

## 2. What changes

**A name in `generates` can end with `*.tmp` if the file is in a directory:**

```toml
generates = [".beacon/briefing.md", ".beacon/.beacon-*.tmp"]
```

The `*` means what it means in `.gitignore`: any characters except `/`. Bahamas asks for the line `/.beacon/.beacon-*.tmp`.

- **A `*` can stand only there,** once, directly before `.tmp` at the end of the name, in lower case. `?`, `[`, `!` and `\`
  stay errors.
- **The name needs a directory,** so `.beacon-*.tmp` alone is an error, because the line may also be written without `/` in
  front, and Git would then apply it everywhere in the repository.
- **That is the whole protection, and it is enough.** Such a line hides only files and directories in that one directory
  whose names end with `.tmp`. Nothing that Bahamas writes is among them, whatever the package is called. A freer pattern
  could do harm: `/go.*` hides `go.mod`, and on a system that ignores upper and lower case `/claude.*` hides `CLAUDE.md`.
- **All other rules for names stay as they are,** also for a name with `*`: it cannot be in the directory of Git or below
  `.claude/hooks`, have a part that Windows reserves for a device, and so on.
- **A hook has to end its temporary names with `.tmp`.** thinktank's does. If a package ever needs another ending, the rule
  can be loosened without harm to older packages; to tighten it later would break them.

**What stays as it is:**

- **The line has to be in `.gitignore` as it is asked for,** with or without `/` in front. Another pattern that covers the
  same files does not count. This is today's rule for exact names. It gives the same answer on every machine, and Bahamas
  does not have to imitate how Git matches patterns. The ticket wanted a covering line to be enough (§6, question 2).
- **Exact names,** the lock, the manifest, the signed text and the number of the format, which is `0`.
- **Bahamas still writes nothing into `.gitignore`** and deletes no leftover file.

If the name has a `*`, the message says "a hook writes files with such names".

## 3. Other ways

| Way | Why not |
|---|---|
| **A directory for each tool, which Bahamas keeps out of Git.** Bahamas writes `.claude/state/<name>/.gitignore`, and hooks write only there. Nobody has to add a line, and every name is covered | The best result for the people in a repository, and the largest change: a new kind of output, a new convention, and new hooks. thinktank's hooks also run where its installer has set them up without Bahamas, so they would need both ways. A branch can also put a link in place of the directory, which each hook would have to notice |
| **A directory that the hook makes for itself,** with a `.gitignore` of its own | Needs nothing from Bahamas and works today. But each tool has to do it and guard it against links. For a file that lies elsewhere, such as the briefing, it replaces the usual way to write by a less usual one |
| **The directory as an exact name in `generates`** | Git and Bahamas accept it today, although the reference speaks of files. The same work in the tool as above |
| **`check` asks Git which files are untracked** | It would report a file only after it is there, and never in CI |
| **The temporary file in the directory of Git,** where nothing can be committed | Needs nothing from Bahamas. But the directory of Git of a worktree lies in the main checkout, which can be on another file system, and then the file cannot simply be renamed. Hooks would write into a directory that Bahamas keeps packages out of |
| **A key of its own, such as `temporary`** | One more key for the same line in `.gitignore` |

The pattern is the smallest change. It fits the usual way to write a file, and thinktank's installer already writes the same
line. None of the other ways is closed by it: if several tools need more than this, the directory from the first row is
the next step. The owner supports that step for later (2027-01-02, STU-84).

## 4. Who notices it

- **`v0.5.0` and older refuse a package with a `*`** and say that the name has other characters than allowed. They also read
  the package that is already in the repository. So a repository that uses packages needs the new version before it takes
  such a package, in its CI and on the machine of everybody who runs `bahamas` there.
- **Today that is only `nassau-process`.** cyber, backer and this repository use no packages, and Bahamas then does not read
  them: `v0.5.0` accepts a source with such a package.
- backer and Karawan start with the new version when they take the hooks.

**What it does not find, as today for exact names:** a line with `!` that takes the pattern back, later in `.gitignore` or in
one of a directory below, a file that is already in the repository, and a file that a hook writes without the package naming it.

## 5. Steps

One ticket and one PR each, each after the one before it.

| # | Step | Repository | Done when |
|---|---|---|---|
| 1 | The pattern in `generates`, with the reference | studio | each rule of §2 has a test that fails without it; `.beacon/.beacon-*.tmp` and `.beacon/*.tmp` are accepted, and `*.tmp`, `.beacon-*.tmp`, `.beacon/a-*`, `.beacon/*.md`, `.beacon/**.tmp`, `.beacon/*-*.tmp`, `*/a.tmp` and `.claude/hooks/*.tmp` are refused; `upgrade` and `check` ask for the line if `.gitignore` lacks it, or has only a similar line that does not ignore the file, or only a wider pattern, and do not ask if it is there; the message has the new wording; a test with Git shows that the line asked for hides such a file and not one in another directory; `adapters.md`, `commands.md` and plan 05 say it, and `adapters.md` also says from which version on |
| 2 | Release `v0.6.0` | studio | the last PR before the tag has the new version in the guides; the owner has pushed the tag, signed and published |
| 3 | The new version in CI, and the pattern in thinktank's package | process | one PR has both, because CI there runs `adapter check` on the package; the checks of the other repositories are green with `v0.6.0`; `generates` has `.claude/.thinktank-*.tmp`; the owner has signed the package |
| 4 | `nassau-process` takes that package | process | `bahamas check` asks for the line if it is removed, and the comment in `.gitignore` about this gap is gone |

- **Step 3 goes together with thinktank's next version** (CYB-581). The signature covers `wiring.toml`, so each change
  of it needs a new one, and this way the owner signs once. Until then the line in `nassau-process` protects that
  repository.
- backer and Karawan need no step of their own. Their tickets for the hooks name `v0.6.0`.
- **All four steps were done on 2027-01-02.** `v0.6.0` has the pattern, thinktank's package 1.19.0 uses it, and `nassau-process`
  works with that package. Without the line in its `.gitignore`, `check` is red there and asks for it.

## 6. Questions for the owner

Answered on 2027-01-02, each as recommended: the pattern now and the directory later, Bahamas asks for its own line, and
step 3 waits.

1. **The pattern, or a directory for each tool (§3, first row)?** Recommended: the pattern. It is small, needs no change in
   thinktank's hooks, and leaves the directory possible. What the directory would do better: nobody has to add a line.
2. **May Bahamas ask for its own line although a wider pattern already covers the files (§2)?** Recommended: yes, as for
   exact names today. The cost is one line more in such a repository.
3. **Shall step 3 wait for CYB-581?** Recommended: yes, for one signature instead of two.

## 7. Premises

| # | Claim | How it was checked |
|---|---|---|
| 1 | `generates` refuses `*`, and `check` asks for each name as a literal line | read `checkPath` and `checkGenerated` in `internal/wiring/parse.go`, `wire` and `hasLine` in `internal/cli/wiring.go`; `v0.5.0` refused a package with the pattern in `adapter check` |
| 2 | With such a leftover file and without the line, `check` finds nothing | the reviewer ran `v0.5.0` in a clone of `nassau-process`, with `--source` and with `--digests-only`: both ended with 0 |
| 3 | Nothing else uses `generates` | searched the code for it |
| 4 | `hasLine` needs no change for a `*`, because it compares text | read; *not tried in a wired repository*, step 1 has the test |
| 5 | In `.gitignore`, `/.claude/.beacon-*.tmp` and the same line without the first `/` hide `.beacon-a1.tmp` in `.claude` of the root, and nothing in `.claude/sub` or `sub/.claude`. A line without any `/`, such as `*.tmp`, also hides files in all other directories | tried with git 2.55 |
| 6 | `/go.*` hides `go.mod`, with `core.ignorecase` `/claude.*` hides `CLAUDE.md`, and a later line with `!` takes a pattern back | the reviewer tried it with git 2.55 on Linux |
| 7 | thinktank's hooks 1.17.0 make the temporary file with the prefix `.thinktank-` and the suffix `.tmp` beside the briefing, and delete it unless they are killed | read `thinktank-common.sh` in the package |
| 8 | thinktank's installer writes the line `.claude/.thinktank-*.tmp`, and `nassau-process` has it with the comment | read `claude_hooks_setup.py` on the main branch of cyber, and `.gitignore` on that of `nassau-process` |
| 9 | `v0.5.0` stops with 2 and a clear message if a repository has `wiring` and the package in the source has a `*`. Without `wiring` it finds the compiled text and the lock current | tried with a copy of the source that has such a package, and a lock that names its commit |
| 10 | `v0.5.0` also reads the `wiring.toml` that is already in the repository | read `internal/claudefiles/claudefiles.go` |
| 11 | Only `nassau-process` has `wiring`; cyber, backer and `nassau-process` use `v0.5.0` in CI, and CI of `nassau-process` runs `adapter check` | read the manifests, workflows and test scripts on the main branches |
| 12 | The signature covers `wiring.toml` | read `Text` in `internal/wiring/wiring.go` |
| 13 | A file can be renamed from a directory below `.claude` to `.claude`, and Git and `adapter check` accept a directory as an exact name in `generates` | tried on Linux |
| 14 | The directory of Git of a worktree lies in the main checkout | looked it up in a worktree with `git rev-parse --git-dir` |
| 15 | How often a hook is killed at this moment | *not verified*. Nothing depends on it: the line costs nothing |

## 8. The unanchored reading

On 2027-01-01 a reviewer that had seen neither this plan nor the ticket got this question and the code at `37bb309`:

> A repository is wired by Bahamas with a package that a tool's maintainers have signed. One of its hooks was killed while
> it ran. Since then `git status` in that repository shows an untracked file, `.claude/.beacon-k3x9q2.tmp`, which must
> never be committed, and `bahamas check` says that everything is in order. What should happen instead, so that neither the
> people in that repository nor the maintainers of the package have to think of such files, and what has to change for it?

**The same answer:** the cause. `generates` takes only exact names, each has to be a literal line in `.gitignore`, and
`check` asks Git nothing. The reader also found that older versions refuse a package with a `*`, and that a pattern can
cover files that have to be checked in, which today's test cannot judge (`checkGenerated`). That is why §2 allows only
`*.tmp`.

**Differences:**

| The reader | Here |
|---|---|
| Would give each package a directory with a `.gitignore` that Bahamas writes | §3, first row. The code does not decide this, so it is question 1 |
| With a pattern, the maintainers of a package still have to think of such files, and people add a line | True. The maintainers name the file once, and `check` then tells the people. The question asked for more than the ticket does, and a directory needs the maintainers too: their hook has to write there |
| A directory in `generates` is already accepted | Confirmed, and added to §3 |
| Did not run `check` in a wired repository with such a file | Done in round 1 (§7, 2) |

## 9. Review log

- 2027-01-01: drafted, with the unanchored reading.
- 2027-01-01: Fable round 1: NOT GREEN, 4 required changes. The draft tied a pattern to the name of the package, and the
  reviewer showed that this can still hide `go.mod` or `CLAUDE.md`. Now only `*.tmp` is allowed, which also makes two other
  rules of the draft unnecessary. The missing premises and the directory of Git (§3) are added.
- 2027-01-01: Fable round 2: NOT GREEN, 1 required change, applied: a name with `*` needs a directory. The optional points
  are applied too.
- 2027-01-01: Fable round 3: GREEN. One sentence in §2 is clearer, as it suggested.
- 2027-01-02: approved by the owner.
- 2027-01-02: complete, see §5.
