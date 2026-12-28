# `bahamas upgrade`, `bahamas sync` and `bahamas check`

```
bahamas upgrade [--major] [--out DIR]
bahamas sync    [--source DIR] [--out DIR]
bahamas check   [--source DIR | --digests-only] [--out DIR]

bahamas sync  --process DIR --binding FILE --target NAME [--target NAME …]
              [--tags A,B] [--param ADAPTER.NAME=VALUE …] [--out DIR] [--outputs-only]
bahamas check (the same arguments as the second form of sync)
```

All of them compile a [process](process-source.md) with a [binding](bindings.md) for the targets. `upgrade` and `sync`
write the files. `check` compares them with the result, writes nothing, and is meant for CI.

- **With a [manifest](manifest.md)**, a repository says itself where its process comes from. `upgrade` takes the newest
  commit and writes it into the lock; `sync` and `check` compile the commit in the lock.
- **Without one**, or to try something else, the arguments name everything. A manifest is then ignored. Any argument
  other than `--out`, `--source`, `--digests-only` and `--major` chooses this form.

`bahamas adapter check` is described with the [adapters](adapters.md#checking-an-adapter). `bahamas version` prints the version, and
`bahamas help` a summary.

## With a manifest

| Argument | Meaning |
|---|---|
| `--out` | the root of the repository, with `.bahamas.toml`; the current directory by default |
| `--source` | `sync` and `check`: a clone of the source that has the commit in the lock. Nothing is fetched. What is not committed there does not count |
| `--digests-only` | `check` only: compare the files with the digests in the lock, without the source |
| `--major` | `upgrade` only: accept a new major version of the process |

- **`upgrade`** looks up `ref`, compiles that commit, and writes the files and the lock. It prints the old and the new
  version and commit. It is the only command that changes the commit in the lock.
  The first `upgrade` creates the lock; without one, `sync` stops.
- **A new major version** needs `--major`. Without it, `upgrade` writes nothing and exits with 1. An older version is
  accepted and named. If the name of the process changes too, the versions are not compared.
- **`sync`** compiles the commit in the lock again, for example after an output was edited or after `targets`, `tags` or
  `params` changed in the manifest. If `[source]` changed, it stops and asks for `upgrade`.
- **`sync` stops if the files of the commit do not have the digests in the lock.** Then the lock was edited, or
  `--source` is not the source that the lock was made from.
- **What is left over** from a target that is no longer chosen is reported and never deleted. The exit code is then 1. A
  file under an earlier name of the process or its output is only reported by the run that changes the name in the lock.
- **`check`** does the same as `sync` and compares the result with the files and the lock instead of writing them. It
  also exits with 1 if `[source]`, `targets`, `tags` or `params` in the manifest are not those in the lock. If
  `[source]` differs, it compares nothing else.
- **`check --digests-only`** needs neither the source nor `git` nor a network. It is for a repository whose CI cannot
  read the source. It believes the lock: it does not find another commit there, nor an output that was changed together
  with its digest. Run the full `check` somewhere else as well.
- **If an output has another content,** `check` names its own version of Bahamas and the one that wrote the lock. Another version can
  compile the same source differently.
- **The warnings** about overlapping targets and the size of `AGENTS.md` come from the compiled text, so
  `--digests-only` does not give them.
- **The source is read with the installed `git`,** 2.29 or newer, with your credentials. Copies are kept in the
  directory for caches of your system, under `bahamas/git`. They can be deleted at any time.

## Without a manifest

| Argument | Meaning |
|---|---|
| `--process` | the directory of the process source |
| `--binding` | the binding |
| `--target` | `agents-md`, `claude-md` or `cursor-rules`; at least one |
| `--tags` | the tags that apply, separated by commas; each has to be in the `tags` of the process |
| `--param` | a parameter of an adapter, by the name the binding gives the adapter; wins over the binding |
| `--out` | the root of the repository, which has to exist; the current directory by default |
| `--outputs-only` | the directory is not the root of a repository, such as a collection of outputs: nothing has to import the output, and targets that overlap are fine |

## Exit codes

| Exit code | `upgrade` and `sync` | `check` |
|---|---|---|
| 0 | all files are written or already current | all files are current |
| 1 | the same, but something has to be done by hand; or `upgrade` found a new major version and wrote nothing | something differs, also in the lock, or has to be done by hand |
| 2 | an error; nothing has changed | an error |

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
- CRLF on disk is no difference, so a checkout on Windows passes `check`. In an `AGENTS.md` whose first marker
  ends with CRLF, the part between the markers is written that way too.
- All files are prepared before the first one is replaced. If replacing fails, the earlier ones are
  put back. The lock is one of these files, and the last one.
- Where a file is a symbolic link, the file it leads to is written and the link stays. If that is outside of the
  directory given by `--out`, or in `.git`, it is an error, also for `check` and for `CLAUDE.md`: someone else's branch
  could otherwise overwrite any file of yours, or show it in the log of your CI.
- The `sync` command that `check` prints is quoted for a POSIX shell.
