# The locked commit has to be on `source.ref`

**Status:** approved by the owner on 2026-12-28, with yes to the question in §7. Complete since
2026-12-29: released as `v0.3.0`, which the CI of `nassau-process`, cyber and backer uses.
**Ticket:** STU-43. **Written against:** `1e13b8c` of this repository.
**Changes:** what `bahamas check` means, as described in [`03-P2A-MANIFEST.md`](03-P2A-MANIFEST.md) §5 and §6. A bare §
means a section of this plan.

---

## 1. The problem

`bahamas check` compiles the commit in the lock. It never asks whether that commit belongs to the branch that the
manifest names. So this passes:

1. In `.bahamas.toml`, set `ref` to a branch of the source that nobody has merged, and run `bahamas upgrade`.
2. Set `ref` back to `main` by hand, in the manifest and in the lock.

`bahamas check --source` then says that everything is current, and agents follow a text that nobody approved. The pull
request shows a new commit in the lock and a new text, but no change in the manifest. Process 1.1.0 asks reviewers to
check changes of the manifest, so that rule does not help here. The review of cyber's first manifest found this. It was
reproduced with `v0.2.0` on 2026-12-28.

**Decided by the owner on 2026-12-28:** the test belongs in `bahamas check`, not in the workflow of each repository.

## 2. What changes

**The full `check` reports a locked commit that `source.ref` does not contain.** The commit has to be the one that `ref`
points to, or one before it in its history.

| Situation | `check` |
|---|---|
| `ref` contains the commit | goes on as today |
| `ref` does not contain it | 1, names the commit and `ref`; goes on and reports what else it finds |
| The source has no tag and no branch with this name, or with `--source` the clone has none | stops with 2 |
| The clone is shallow, and the commit is not found in the history it has | stops with 2 and asks for a complete clone |

- **The message says what to do:** merge the commit in the source, or run `bahamas upgrade`; with `--source` also: fetch
  in the clone, which may be out of date. It does not propose `sync`, which would write the same text again.
- **`check --digests-only` does not find it**, because it has no source. Its documentation says so.
- **`upgrade` needs no test:** it takes the commit from `ref`.
- **`sync` does not test it.** It writes what the lock says, and `check` judges the result.
- **`check` and `sync` get `--offline`** (§4).
- **`check` with the arguments of P1 stays as it is.** It has no manifest and no lock.
- **The formats stay at 0** and no key changes. `docs/reference/manifest.md` says two new
  things about `source.ref`: it has to contain the locked commit, and it cannot be `HEAD`.

**Trying a process before it is merged still works.** `ref` then names the branch, and a reviewer sees that in the
manifest.

**If the history of the source is rewritten,** every repository whose commit is gone from `ref` turns red until its next
`upgrade`. That is wanted: the approved history no longer contains what they use.

## 3. What `ref` means in a clone

With `--source DIR` nothing is fetched, so the clone has to answer. The first of these that exists counts:

1. `refs/tags/<ref>`, because `upgrade` also prefers a tag;
2. `refs/remotes/origin/<ref>`, what the server had at the last fetch;
3. `refs/heads/<ref>`, for a bare clone or a mirror, which has no `origin/`.

- **`origin/main` comes before the local `main`,** because the local one can contain commits that nobody has pushed, or
  can be far behind.
- **Only the first one counts.** If any of them were enough, a local branch could stand in for the merge.
- **`HEAD` is refused as a name** where the manifest is read, so by every command, and in lower case too. A clone would
  otherwise accept it through `refs/remotes/origin/HEAD`. With an ordinary source `upgrade` does not find it today either.
- A clone whose remote has another name than `origin` falls back to its local branch. The reference says so.
- The clone is trusted for this. Its files are checked against digests, but its history is not: whoever can write into
  the clone can forge it. In CI the job makes the clone itself, and a pull request in the repository that is checked
  cannot reach it.

**A shallow clone gives wrong answers.** Tried with git 2.55: if the history between the two commits is missing, git says
"not contained" although it is. Therefore the third and fourth row in §2 are errors and not findings. A shallow
clone that does contain the answer, such as one whose newest commit is the locked one, still passes.

## 4. What it means without `--source`

Then the source is in Bahamas's cache, which holds commits and no current branches. Today `check` asks the server only
if the locked commit is not in the cache. To know what `ref` contains, it has to ask every time.

**`check` without `--source` asks the server for `ref`,** as `upgrade` does, and stops with 2 if it cannot. The message
names `--offline`, `--source` and `--digests-only`.

- It costs about 0.7 seconds, measured against GitHub, and a fetch when `ref` has moved. For a private source it needs
  your credentials every time.
- In return, `check` means the same everywhere. If only the form with `--source` tested this, a developer would see
  green and CI red for the same files.
- A warning in place of the error was considered. A CI job without `--source` would then pass whenever the server does
  not answer.

**`--offline` is for working without a network,** as the owner asked on 2026-12-28. Bahamas then contacts no server and
uses only what the cache has.

| | With `--offline` |
|---|---|
| `check` | compiles the locked commit from the cache and compares, as `v0.2.0` does. It does not test whether `ref` contains the commit, and says so at the end of its report. The exit code is that of what it did compare. If it proposes `sync`, then with `--offline` |
| `sync` | writes the files as always; without `--offline` it asks the server only if the cache lacks the commit |
| The commit is not in the cache | both stop with 2 and say to run the command once without `--offline` |
| `upgrade` | does not have it, because it always needs the server |

- **It has to be asked for.** Bahamas never falls back to it by itself, or a green `check` would no longer say what was
  tested.
- **It excludes `--source` and `--digests-only`.** Neither of them contacts a server, and `--source` does test `ref`. With
  the arguments of P1 it is an error, as those two are.
- **It is not for CI.** The reference says so.
- Testing against what the cache last saw of `ref` was considered. "Not contained" could then also mean "merged since",
  so the answer would often be none, for more code.

## 5. What it still does not find

- **An older commit of `ref`.** Somebody can set the lock back to an earlier approved version, with matching digests. The
  text was approved once.
- **A tag in the source with the name of the branch.** `upgrade` and `check` prefer a tag, so a tag `main` on an unmerged
  commit wins over the branch. Whoever can push to the source can do that. Bahamas trusts what the source calls `main`.
- **A lock whose commit is another one with the same files,** if `ref` contains it. The text is the same.
- **With `--offline`, an unmerged commit** (§4).
- **Anything in a public repository before the merge.** Its CI has only `--digests-only`. The nightly job of the source
  finds it by the next morning.

## 6. Steps

One ticket and one PR each, each after the one before it.

| # | Step | Repository | Done when |
|---|---|---|---|
| 1 | The test in `check` and `--offline`, with the reference and `bahamas help` | studio | each row of §2 has a test that fails without it, in each form in which it can occur; so has each rule of §3, for `--source`; without `--source`, `check` stops with 2 if the server does not answer; each row and each rule about `--offline` in §4 has a test, and one shows that no server is contacted; a local branch with an unmerged commit does not count; the case in §1 is a test; a manifest with the `ref` `HEAD` is refused; nothing from the clone's configuration runs; plan 03 names this plan where it is replaced |
| 2 | Release `v0.3.0` | studio | `docs/getting-started.md` names `v0.3.0`, in the last PR before the tag; the owner has pushed the tag |
| 3 | The new version in CI | process | `tests/install.sh` has `v0.3.0`; the nightly job finds a repository with an unmerged commit, shown by a case in `tests/repositories-test.sh`; the job is green for the real list |
| 4 | The new version in CI | cyber (CYB), backer (BAK) | the version and checksum in the workflow are new; CYB-544 is closed |

- **Step 3 has to change the test there.** `repositories-test.sh` checks against its own checkout. In a pull request the
  commit under test is not on `origin/main` there, so the new `check` would rightly report it. The test needs a clone in
  which that commit is on `main` and on the other branch that one case uses, and `repositories.sh` a way to name that clone.
- **For cyber the test takes effect with step 4,** in its pull requests. backer only uses
  `--digests-only`, so there the new version finds nothing more and only keeps the versions together. `nassau-studio`
  builds Bahamas from its own code in CI and has no version to raise.
- cyber and backer are changed by tickets of their own. The coordinator writes the texts, the owner files them.
- **P2a's gate does not wait for this.** Until step 4, whoever reviews an upgrade confirms that the commit is on `main`.

## 7. Question for the owner

**May `check` without `--source` need the network, unless `--offline` is given (§4)?** Recommended: yes. CI of cyber and
the nightly job use `--source` and are not affected.

## 8. Not verified

- The oldest git that gives these answers. The commands are older than 2.29, which the reference asks for; CI does not
  test that version.
- How a check behaves on a host other than GitHub.

## 9. Review log

- 2026-12-28: drafted.
- 2026-12-28: Fable round 1: NOT GREEN, 3 required changes, all applied: `nassau-studio` has no version to raise in step 4,
  a tag with the name of a branch is named in §5, and the gate of step 1 says which test belongs to which form. The
  optional points are applied too.
- 2026-12-28: Fable round 2: NOT GREEN, 1 required change, applied: where `HEAD` is refused, and its test.
- 2026-12-28: Fable round 3: GREEN.
- 2026-12-28: `--offline` added at the owner's request (§2, §4, §5, §6, §7). Fable: GREEN; three
  optional points applied.
