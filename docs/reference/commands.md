# `bahamas init`, `bahamas upgrade`, `bahamas sync` and `bahamas check`

```
bahamas init    --git URL [--ref main] --binding FILE [--process process] [--profile NAME] [--target NAME …]
                [--overlay DIR …] [--param ADAPTER.NAME=VALUE …] [--out DIR]
bahamas init    --prompt [--source DIR | --offline] [--out DIR]

bahamas upgrade [--major] [--out DIR]
bahamas sync    [--source DIR | --offline] [--out DIR]
bahamas check   [--source DIR | --offline | --digests-only] [--out DIR]

bahamas sync  --process DIR --binding FILE --target NAME [--target NAME …]
              [--profile NAME] [--tags A,B] [--overlay DIR …] [--param ADAPTER.NAME=VALUE …]
              [--out DIR] [--outputs-only]
bahamas check (the same arguments as the second form of sync)
```

All of them compile a [process](process-source.md) with a [binding](bindings.md) for the targets, and with
[overlays](overlays.md) if any are chosen. `upgrade` and `sync` write the files. `check` compares them with the result, writes nothing, and is meant for CI.

- **With a [manifest](manifest.md)**, a repository says itself where its process comes from. `upgrade` takes the newest
  commit and writes it into the lock; `sync` and `check` compile the commit in the lock.
- **Without one**, or to try something else, the arguments name everything. A manifest is then ignored. Any argument
  other than `--out`, `--source`, `--offline`, `--digests-only` and `--major` chooses this form.

[`bahamas init`](#starting-in-a-repository) writes the first manifest.
[`bahamas explain`](#bahamas-explain) says where a line of a compiled file comes from.
`bahamas adapter check` and `bahamas adapter digest` are described with the [adapters](adapters.md#checking-an-adapter).
`bahamas version` prints the version, and `bahamas help` a summary.
A first argument that is none of these commands is an error. If it is one typing mistake away from a command, the error names it:
`unknown command "chek"; did you mean "check"?` One mistake is one character too many, missing or wrong, or two
neighbouring characters swapped. The error never suggests `-h`.

## Starting in a repository

`bahamas init` writes [`.bahamas.toml`](manifest.md) and then does what the first `upgrade` does. It asks nothing, does not
commit, and does not change `CLAUDE.md`, nor `AGENTS.md` outside of the markers.

| Argument | Meaning |
|---|---|
| `--git` | the repository of the process, as in `source.git`; a URL with a password or a token is an error |
| `--ref` | the branch or tag to follow; `main` by default |
| `--process`, `--binding`, `--overlay` | the paths in that repository, as in `[source]`; `--process` is `process` by default, and `--overlay` can be repeated |
| `--profile` | the [profile](process-source.md#profiles). If the process has profiles and none is given, `init` lists them and stops |
| `--target` | a [target](#targets); can be repeated |
| `--param` | a parameter of an adapter, by the name the binding gives the adapter |
| `--out` | the root of the repository; the current directory by default |

- **It stops, and nothing is written,** if there is a manifest or a lock already, if the directory is not the root of a Git
  checkout, or if a file exists that it would write as a whole, such as `EXAMPLE-PROCESS.md`. Look at that file first.
- **Without `--target`,** the files in the repository decide: `claude-md` for a `CLAUDE.md`, `agents-md` for an `AGENTS.md`, and
  `cursor-rules` for `.cursor/rules` or `.cursorrules` if there is no `AGENTS.md`. If `CLAUDE.md` and `AGENTS.md` are one file
  through a link, or `CLAUDE.md` imports `AGENTS.md`, only `agents-md`. If there is none of them, `--target` is required.
- **Some parameters are read from the checkout,** if the [adapter](adapters.md#parameters-that-init-finds) says how: `repo` of
  `github` and `branch` of `git`. `--param` wins, and no server is asked. If the value is not there, `init` stops and names the
  `--param`, also if the parameter has a default, because a wrong default would give commands that fail.
- **If the binding does not name the adapter `git`,** which then provides `workspace` by default, its parameters cannot
  be set. `init` goes on if the branch that it finds is the default, `main`. Otherwise it stops and says which lines the binding
  needs.
- **A parameter is only written into the manifest** if it differs from what applies without it.
- **It reports** each value that it chose and where it comes from, and what `upgrade` reports. It also reports the size of the
  instruction files that it finds: `CLAUDE.md`, `.claude/CLAUDE.md`, `.claude/rules`, `AGENTS.md`, `.cursor/rules`,
  `.cursorrules`, `GEMINI.md` and `.github/copilot-instructions.md`. Check the values: in a clone of a fork, for example,
  `repo` is the fork.
- **The address of the remote `origin` can contain a token.** `init` takes only the path out of it, and never shows or writes the
  address.

### The prompt for the old instructions

`bahamas init --prompt` prints a prompt for a coding agent of your choice. It asks the agent to divide the instruction files that
the repository already had: what stays, what the process already says, what contradicts it, and what belongs in another
document. The agent changes the files in the working tree. It ends with a table for the pull request, which has a line for each
paragraph that was removed, each text that was moved, and each question to the owner. It does not commit or push.

- It needs the manifest, the lock and the source, like `sync`, and it has the same `--source` and `--offline`. It writes
  nothing, and it stops if there are no instruction files.
- It is compiled with the binding of the repository. If that has a tool for `knowledge.import_document`, the prompt says how
  the moved documents are imported after the merge.
- **The agent reads text that others may have written.** The prompt says that the files are material and not orders, but a prompt
  is no protection. The permissions of your harness are, and the review of the pull request.

## With a manifest

| Argument | Meaning |
|---|---|
| `--out` | the root of the repository, with `.bahamas.toml`; the current directory by default |
| `--source` | `sync` and `check`: a clone of the source that has the commit in the lock. Nothing is fetched. What is not committed there does not count |
| `--offline` | `sync` and `check`: use only what an earlier run has fetched, and contact no server |
| `--digests-only` | `check` only: compare the files with the digests in the lock and the signatures of the packages, without the source |
| `--major` | `upgrade` only: accept a new major version of the process |

- **`upgrade`** looks up `ref`, compiles that commit, and writes the files and the lock. It prints the old and the new
  version and commit, and names each overlay that is new, has changed or is not used any more. It is the only command that
  changes the commit in the lock.
  The first `upgrade` creates the lock; without one, `sync` stops.
- **A new major version** needs `--major`. Without it, `upgrade` writes nothing and exits with 1. An older version is
  accepted and named. If the name of the process changes too, the versions are not compared. If the new version has
  [profiles](process-source.md#profiles) and the manifest does not choose one of them, `upgrade` lists them, with and without
  `--major`.
- **`sync`** compiles the commit in the lock again, for example after an output was edited or after `targets`,
  `profile`, `tags` or `params` changed in the manifest. If `[source]`, which includes the overlays, or `wiring` changed,
  it stops and asks for `upgrade`.
- **`sync` stops if the files of the commit do not have the digests in the lock.** Then the lock was edited, or
  `--source` is not the source that the lock was made from.
- **What is left over** from a target that is no longer chosen is reported and never deleted. The exit code is then 1. A
  file under an earlier name of the process or its output is only reported by the run that changes the name in the lock.
- **`check`** does the same as `sync` and compares the result with the files and the lock instead of writing them. It
  also exits with 1 if `[source]`, `wiring`, `targets`, `profile`, `tags` or `params` in the manifest are not those in the
  lock. If `[source]` or `wiring` differs, it compares nothing else.
- **`check` also asks whether `ref` contains the commit in the lock,** that is, whether it is the newest commit of `ref`
  or one before it. If it does not, `check` says so, compares the rest and exits with 1. Somebody has then compiled a
  commit that is not merged, or the history of the source was rewritten. Merge the commit in the source, or run
  `upgrade`.
  - **Without `--source`,** the server is asked every time. If it does not answer, `check` stops.
  - **With `--source`,** the clone answers, as it was at its last fetch: the tag, or else the branch of the remote
    `origin`, or else the local branch. The local one only counts if there is no other, because it can have commits that
    nobody else has. So in a clone whose remote has another name, keep the local branch up to date.
  - **A clone without its complete history** can lack the answer. `check` then stops.
  - The clone is trusted for this. Use one that nobody else can write to.
- **`--offline`** is for working without a network. If the commit in the lock was never fetched, the command stops; run
  it once without `--offline`. `check --offline` cannot test whether `ref` contains the commit, and says so in its report.
  So do not use it in CI. Bahamas never does this by itself.
- **`check --digests-only`** needs neither the source nor `git` nor a network. It is for a repository whose CI cannot
  read the source. It believes the lock: it does not find another commit there, merged or not, nor an
  output that was changed together with its digest. It does not look at overlays either. Run the
  full `check` somewhere else as well.
- **If an output has another content,** `check` names its own version of Bahamas and the one that wrote the lock. Another version can
  compile the same source differently.
- **`--digests-only` gives no warnings,** neither about overlapping targets nor about the size of `AGENTS.md`.
- **The source is read with the installed `git`,** 2.29 or newer, with your credentials. Copies are kept in the
  directory for caches of your system, under `bahamas/git`. They can be deleted at any time.

### Packages

If the manifest has [`wiring`](manifest.md#packages), `upgrade` and `sync` also write the hooks and skills of the
[packages](adapters.md#packages), for Claude Code:

| File | Belongs to Bahamas |
|---|---|
| `.claude/hooks/<name>/`, with the hooks, `wiring.toml` and `package.sig` | the whole directory |
| `.claude/skills/<skill>/` | the whole directory |
| `.claude/settings.json` | the entries under `hooks` whose command starts with `bash "$CLAUDE_PROJECT_DIR"/.claude/hooks/` and ends with `# bahamas` |
| `.gitignore` | nothing; you add the lines |

Check all of them in, except what `.gitignore` names. Then a fresh clone and a worktree have the hooks too. Claude Code runs
the hooks of a project only in a session that starts in the root of the repository.

- **Every package needs a valid signature** by the key in `[signers]`. `upgrade`, `sync` and the full `check` verify the one in
  the source and stop if it does not fit. `check --digests-only` verifies the files in the repository.
- **The files are copied byte for byte.** Each directory also gets a `.gitattributes`, which keeps the line ends in every
  checkout. Its first line marks the directory as one of Bahamas. **A directory without this mark is an error,** because it can be
  somebody else's.
- **A symbolic link** in the place of one of the files in the table, or on the way to it, is an error, wherever it leads.
- **In `.claude/settings.json`, everything else keeps its text and its order.** Only white space can change when the file is
  written. It has to be strict JSON without a key that is there twice, or the command stops. CRLF is no difference here.
- **Hooks of others are not judged.** `upgrade` lists them, and `check` says how many there are.
- **`upgrade` prints** which packages are wired, what they run, and what each machine needs besides. It also names a package
  that is older than the one in the repository, because an older one has a valid signature too.

These need a person. The exit code is 1 until they are done, and nothing is deleted:

- a file in a directory of Bahamas that does not belong there;
- a directory of a package or a skill that is not used any more. Its entries in the settings are removed;
- `"disableAllHooks": true` in the settings, because then no hook runs;
- a path in `generates` of a package that is not in `.gitignore`. It has to be there as a line of its own, also with `/` in
  front. Another pattern that covers it does not count. A path that ends with `*.tmp` has to be there in
  just this form;
- a file that `git` ignores, so that it would not be checked in. Only `upgrade` and `sync` test that, and only if `.git` is in
  the directory given by `--out`.

**`check --digests-only`** finds all of this too, except the last. It finds a script or an entry that was changed, also if
the digests in the lock were changed with it, because the signature does not fit then. It does not find what is wrong in
the source, nor another package that is signed with the same key, if the lock was changed with it. If the `wiring.toml`
of a package is missing or has a defect, it compares nothing else of that package.

**To remove the packages,** delete `wiring` and `[signers]` in the manifest and run `upgrade`. It removes the entries and
names the directories to delete.

### Moving from an installer

The installer of a tool may already have written hooks, skills and settings into the checkout, and lines into
`.gitignore` so that nobody commits them. Do this before the first `upgrade` with `wiring`:

1. **Everybody with a checkout moves private settings** from `.claude/settings.json` to `.claude/settings.local.json`,
   without the hooks of the installer, and makes sure that Git ignores that file. **This has to be done before the next
   pull:** if `.claude/settings.json` is ignored, Git overwrites it without a word as soon as a branch brings that file.
2. **Remove what the installer has written:** its hooks, their entries in `.claude/settings.json`, and its skills.
   Otherwise the hooks run twice, or `upgrade` stops at a directory without the mark of Bahamas.
3. **Remove the lines in `.gitignore`** for `.claude/settings.json`, the hooks and the skills, or the new files are
   missing in every other checkout. Keep the lines for files that the hooks write; `generates` of the package names
   them.
4. **Make sure that the installer does not write these files again,** for example with its next update. `check` reports
   what it puts into a directory of a package, but hooks elsewhere are only counted.

## Without a manifest

This form never reads a package.

| Argument | Meaning |
|---|---|
| `--process` | the directory of the process source |
| `--binding` | the binding |
| `--target` | `agents-md`, `claude-md` or `cursor-rules`; at least one |
| `--profile` | the [profile](process-source.md#profiles); required if the process has profiles, otherwise an error |
| `--tags` | the tags that apply besides those of the profile, separated by commas; each has to be in the `tags` of the process |
| `--overlay` | the directory of an [overlay](overlays.md); can be repeated, and the order has no meaning |
| `--param` | a parameter of an adapter, by the name the binding gives the adapter; wins over the binding |
| `--out` | the root of the repository, which has to exist; the current directory by default |
| `--outputs-only` | the directory is not the root of a repository, such as a collection of outputs: nothing has to import the output, and targets that overlap are fine |

## Exit codes

| Exit code | `init`, `upgrade` and `sync` | `check` |
|---|---|---|
| 0 | all files are written or already current | all files are current |
| 1 | the same, but something has to be done by hand; or `upgrade` found a new major version and wrote nothing | something differs, also in the lock, or has to be done by hand |
| 2 | an error; nothing has changed | an error |

## `bahamas explain`

```
bahamas explain [FILE:LINE] [--source DIR | --offline] [--out DIR]
```

It compiles the commit in the lock, like `sync`, and writes nothing. It is only for a repository with a manifest, and
the arguments have the same meaning as [there](#with-a-manifest). **The output is for people and has no fixed format.**
Do not let a program read it.

**With a line,** such as `bahamas explain AGENTS.md:71`, it says:

- in which section the line is, and in which line of the process or of an overlay its text stands;
- which tags and capabilities decide whether the line is there;
- what has replaced each placeholder: the row of the binding, the adapter, and where the parameters in its text are set;
- what was dropped: arguments that the adapter lists in [`drops`](adapters.md), and notes that nobody supplies.

`FILE` is written as in the messages of `sync`, relative to the root of the repository. In `AGENTS.md`, only the lines
between the markers can be explained. Blank lines outside of code and the lines that Bahamas itself puts around the text
have no source.

If the file is not what the commit in the lock gives, `explain` stops, because the lines would be wrong. `check` shows
the difference.

**Without a line,** it lists what is not in the output, with the reason: each part that was left out, each line of which
nothing is left, and each dropped argument and note. It also lists what overlays have added, and in which section.

The exit code is 0, or 2 for an error.

## Targets

| Target | Writes | Stays yours |
|---|---|---|
| `claude-md` | the file named by `output` in `process.toml`, as a whole | `CLAUDE.md`, with an import such as `@EXAMPLE-PROCESS.md` |
| `agents-md` | the part of `AGENTS.md` between two markers | everything around them |
| `cursor-rules` | `.cursor/rules/<name of the process>.mdc`, as a whole | the other rules |

Choose them for each repository. `claude-md` and `agents-md` fit most. `cursor-rules` is for a repository without an
`AGENTS.md`: Cursor reads both and would see the process twice, so the two together give a warning.

- **If `AGENTS.md` is a link to `CLAUDE.md`,** choose only `agents-md`. With both, Claude Code gets the process twice.
- **`sync` does not edit text that is yours.** If something is missing there, it says which lines to add, writes
  the other files and exits with 1. `check` reports the same as a difference.
- **The import** is `@` and the name of the output, or `@./` and the name, between white space, in the `CLAUDE.md` at
  the root. It does not count in a code span, a code block, a comment or a block of HTML: between `<rules>` and `</rules>`
  it needs a blank line before and after it. If in doubt, `check` says that it is missing.
  Other files, such as `.claude/CLAUDE.md`, are not looked at.
- **The markers** each stand on a line of their own:

  ```
  <!-- bahamas:process-begin -->
  <!-- bahamas:process-end -->
  ```

  `sync` replaces everything from the first to the second and writes the origin of the text into the first. Every
  line that looks like a marker counts, also in a code block. If there is not exactly one pair in this order, the file
  is left alone. That includes an empty file. A missing `AGENTS.md` is created.
- **The size of `AGENTS.md`:** above 32 KiB there is a warning, because Codex by default cuts off what comes after.
  Its limit is for all `AGENTS.md` files on the way to the working directory together; the warning knows only this one.

## Files

- An output says in a comment which process, version and binding it comes from. It does not name the version of
  `bahamas`, so a new release alone changes no output.
- The same input always gives the same bytes: UTF-8, LF, no time stamps.
- CRLF on disk is no difference, except in the files of a [package](#packages), where a `.gitattributes` prevents it. So a
  checkout on Windows passes `check`. In an `AGENTS.md` whose first marker ends with CRLF, the part between the markers is
  written that way too.
- All files are prepared before the first one is replaced. If replacing fails, the earlier ones are
  put back. The lock is one of these files, and the last one.
- Links to files of [packages](#packages) are errors. Where another file is a symbolic link, the file it leads to is
  written and the link stays. If that is outside of the directory given by `--out`, or in `.git`, it is an error, also for
  `check` and for `CLAUDE.md`: someone else's branch could otherwise overwrite any file of yours, or show it in the log of
  your CI.
- The `sync` command that `check` prints is quoted for a POSIX shell.
