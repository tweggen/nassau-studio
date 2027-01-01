# Files of hooks whose names nobody knows in advance

**Status:** draft, waits for the owner's approval.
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

**A name in `generates` can have one `*`, in its last part:**

```toml
generates = [".beacon/briefing.md", ".beacon/.beacon-*.tmp"]
```

It means what it means in `.gitignore`: any characters except `/`. Bahamas asks for the line `/.beacon/.beacon-*.tmp`.

| Rule for a name with `*` | Why |
|---|---|
| Only one `*`, and only in the last part | More is not needed, and a person who signs has to see at once what it covers. `?`, `[`, `!` and `\` stay errors |
| The last part starts with the `name` of the package, or with a dot and that name. Then comes `-`, `_` or `.`, and the `*` somewhere after that | The pattern then covers only files that carry the name of the tool. `*.md` or `.claude/*.tmp` would also hide files of other people |
| It can cover nothing that has to be checked in: no file in the list that `generates` already has, and no directory above one | A package named `settings` could otherwise hide `.claude/settings.json` with `.claude/settings.*`. Upper and lower case do not count here, as today |
| All other rules for names stay as they are | the directory of Git, names of devices on Windows, a part that ends with a dot, two names that differ only in case |

**What stays as it is:**

- **The line has to be in `.gitignore` as it is asked for,** with or without `/` in front. Another pattern that covers the
  same files does not count. This is today's rule for exact names. It gives the same answer on every machine, and Bahamas
  does not have to imitate how Git matches patterns. The ticket wanted a covering line to be enough (§6, question 2).
- **Exact names,** the lock, the manifest, the signed text and the number of the format, which is `0`.
- **Bahamas still writes nothing into `.gitignore`** and deletes no leftover file.

The message says "a hook writes files with such names" if there is a `*`.

## 3. Other ways

| Way | Why not |
|---|---|
| **A directory for each tool, which Bahamas keeps out of Git.** Bahamas writes `.claude/state/<name>/.gitignore`, and hooks write only there. Nobody has to add a line, and every name is covered | The best result for the people in a repository, and the largest change: a new kind of output, a new convention, and new hooks. thinktank's hooks also run where its installer has set them up without Bahamas, so they would need both ways. A branch can also put a link in place of the directory, which each hook would have to notice |
| **A directory that the hook makes for itself,** with a `.gitignore` of its own | Needs nothing from Bahamas and works today. But each tool has to do it and guard it against links. For a file that lies elsewhere, such as the briefing, it replaces the usual way to write by a less usual one |
| **The directory as an exact name in `generates`** | Git and Bahamas accept it today, although the reference speaks of files. The same work in the tool as above |
| **`check` asks Git which files are untracked** | It would report a file only after it is there, and never in CI |
| **A key of its own, such as `temporary`** | One more key for the same line in `.gitignore` |

The pattern is the smallest change. It fits the usual way to write a file, and thinktank's installer already writes the same
line. None of the other ways is closed by it: if several tools need more than this, the directory from the first row is
the next step.

## 4. Who notices it

- **`v0.5.0` and older refuse a package with a `*`** and say that the name has other characters than allowed. So a
  repository that uses packages needs the new version in its CI before it takes such a package.
- **Today that is only `nassau-process`.** cyber, backer and this repository use no packages, and Bahamas then does not read
  them: `v0.5.0` accepts a source with such a package.
- backer and Karawan start with the new version when they take the hooks.

**What it does not find, as today for exact names:** a later line in `.gitignore` that takes the pattern back with `!`, a
file that is already in the repository, and a file that a hook writes without the package naming it.

## 5. Steps

One ticket and one PR each, each after the one before it.

| # | Step | Repository | Done when |
|---|---|---|---|
| 1 | The pattern in `generates`, with the reference | studio | each rule of §2 has a test for an accepted and a refused name, and fails without the rule; `.git-*` is accepted for a package `git`, and `.git*` is not; `upgrade` and `check` ask for the line if `.gitignore` lacks it, or has only a similar line that does not ignore the file, or only a wider pattern, and do not ask if it is there; a test with Git shows that the line asked for hides such a file and not one in another directory; `adapters.md`, `commands.md` and plan 05 say it |
| 2 | Release `v0.6.0` | studio | the last PR before the tag has the new version in the guides; the owner has pushed the tag, signed and published |
| 3 | The new version in CI, and the pattern in thinktank's package | process | CI uses `v0.6.0`; `generates` has `.claude/.thinktank-*.tmp`; the owner has signed the package |
| 4 | `nassau-process` takes that package | process | `bahamas check` asks for the line if it is removed, and the comment in `.gitignore` about this gap is gone |

- **Step 3 goes together with thinktank's next version** (CYB-581), because each change of `wiring.toml` needs a signature.
  Then the owner signs once. Until then the line in `nassau-process` protects that repository.
- backer and Karawan need no step of their own. Their tickets for the hooks name `v0.6.0`.

## 6. Questions for the owner

1. **The pattern, or a directory for each tool (§3, first row)?** Recommended: the pattern. It is small, needs no change in
   thinktank's hooks, and leaves the directory possible. What the directory would do better: nobody has to add a line.
2. **May Bahamas ask for its own line although a wider pattern already covers the files (§2)?** Recommended: yes, as for
   exact names today. The cost is one line more in such a repository.
3. **Shall step 3 wait for CYB-581?** Recommended: yes, for one signature instead of two.

## 7. Premises

| # | Claim | How it was checked |
|---|---|---|
| 1 | `generates` refuses `*`, and `check` asks for each name as a literal line | read `checkPath` and `checkGenerated` in `internal/wiring/parse.go`, `wire` and `hasLine` in `internal/cli/wiring.go`; `v0.5.0` refused a package with the pattern in `adapter check` |
| 2 | Nothing else uses `generates` | searched the code for it |
| 3 | `hasLine` needs no change for a `*`, because it compares text | read; *not tried in a wired repository*, step 1 has the test |
| 4 | In `.gitignore`, `/.claude/.beacon-*.tmp` and the same line without the first `/` hide `.beacon-a1.tmp` in `.claude` of the root, and nothing in `.claude/sub` or `sub/.claude`. A pattern without any `/` also hides files in other directories | tried with git 2.55 |
| 5 | `/.claude/s*` hides `.claude/settings.json`, and a later line with `!` takes a pattern back | tried with git 2.55 |
| 6 | thinktank's hooks 1.17.0 make the temporary file with the prefix `.thinktank-` and the suffix `.tmp` beside the briefing, and delete it unless they are killed | read `thinktank-common.sh` in the package |
| 7 | thinktank's installer writes the line `.claude/.thinktank-*.tmp` | read `claude_hooks_setup.py` on the main branch of cyber |
| 8 | `v0.5.0` accepts a source whose package has a `*` if the repository has no `wiring`, and stops with 2 and a clear message if it has | tried on copies |
| 9 | Only `nassau-process` has `wiring`; cyber, backer and `nassau-process` use `v0.5.0` in CI | read the manifests and workflows on the main branches |
| 10 | A file can be renamed from a directory below `.claude` to `.claude`, and a directory as an exact name in `generates` is ignored by Git | tried on Linux; the unanchored reader had `adapter check` accept such a name |
| 11 | How often a hook is killed at this moment | *not verified*. Nothing depends on it: the line costs nothing |

## 8. The unanchored reading

On 2027-01-01 a reviewer that had seen neither this plan nor the ticket got this question and the code at `37bb309`:

> A repository is wired by Bahamas with a package that a tool's maintainers have signed. One of its hooks was killed while
> it ran. Since then `git status` in that repository shows an untracked file, `.claude/.beacon-k3x9q2.tmp`, which must
> never be committed, and `bahamas check` says that everything is in order. What should happen instead, so that neither the
> people in that repository nor the maintainers of the package have to think of such files, and what has to change for it?

**The same answer:** the cause. `generates` takes only exact names, each has to be a literal line in `.gitignore`, and
`check` asks Git nothing. The reader also found that older versions refuse a package with a `*`, and that a pattern can
cover files that have to be checked in, which today's test cannot judge (`checkGenerated`). §2 has a rule for that.

**Differences:**

| The reader | Here |
|---|---|
| Would give each package a directory with a `.gitignore` that Bahamas writes | §3, first row. The code does not decide this, so it is question 1 |
| With a pattern, the maintainers of a package still have to think of such files, and people add a line | True. The maintainers name the file once, and `check` then tells the people. The question asked for more than the ticket does, and a directory needs the maintainers too: their hook has to write there |
| A directory in `generates` is already accepted | Confirmed, and added to §3 |
| Did not run `check` in a wired repository with such a file | Nor has this plan; step 1 has the test |

## 9. Review log

- 2027-01-01: drafted, with the unanchored reading.
