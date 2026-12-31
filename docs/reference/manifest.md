# The manifest and the lock

**Format 0** for both. It may change until version 1 is declared.

A repository says in `.bahamas.toml` where its process comes from. Bahamas writes into `.bahamas.lock` what exactly it
compiled. Both stand in the root of the repository and are checked in. [`bahamas init`](commands.md#starting-in-a-repository)
can write the first manifest. The other commands are [`bahamas upgrade`, `bahamas sync` and
`bahamas check`](commands.md#with-a-manifest). `check` finds out whether the manifest, the lock and the files still belong together.

## `.bahamas.toml`

```toml
format = 0
targets = ["claude-md"]
profile = "service"
tags = []

[source]
git = "https://example.com/team/process.git"
ref = "main"
process = "process"
binding = "bindings/house.toml"
overlays = ["overlays/roadmap"]

[params.github]
repo = "example/project"
```

| Key | Meaning |
|---|---|
| `format` | `0` |
| `targets` | `agents-md`, `claude-md` or `cursor-rules`; at least one |
| `profile` | the [profile](process-source.md#profiles) of the repository; required if the process has profiles, otherwise an error |
| `tags` | the tags that apply besides those of the profile; each has to be in the `tags` of the process; optional |
| `wiring` | the harnesses that get the [packages](#packages) of the adapters; only `claude-code` exists; optional |
| `signers.NAME` | the public key that signs the package of the adapter `NAME`; required for each package that is used |
| `source.git` | the Git repository with the process, by `https://` or `ssh://` |
| `source.ref` | the name of the tag or branch that `upgrade` follows and whose history has to contain the commit in the lock; without `refs/heads/`; if there are both, the tag. A commit is not possible, because the lock has it, and neither is `HEAD` |
| `source.process` | the directory of the [process source](process-source.md) in that repository; `.` if it is the root |
| `source.binding` | the [binding](bindings.md) in that repository |
| `source.overlays` | the directories of the [overlays](overlays.md) in that repository; optional |
| `params.ADAPTER.NAME` | a parameter of an adapter, by the name the binding gives the adapter; wins over the binding; optional |

- An unknown key is an error. Upper and lower case count, so `Targets` is an unknown key.
- The order in `targets`, `tags`, `wiring` and `source.overlays` has no meaning. A name can only be there once. Tags and
  the profile are lower-case words.
- A parameter is a text on one line and not empty, also if it is a number: `"5"`.
- **The URL cannot contain a password or a token,** because the file is checked in. `git` gets them from its credential
  helper, or from your key with `ssh://`. The short form `git@example.com:team/process.git` is written as
  `ssh://git@example.com/team/process.git`.
- Paths are written with `/`, without `./` in front or `/` at the end. They cannot contain `..` or start with `-`.
- The process, the overlays, the binding and its adapters have to be in the same repository, or built in. A symbolic link or a
  submodule on the way to one of their files is an error.
- **`profile` and `source.overlays` need a newer Bahamas than `v0.4.0`.** Older versions stop with an error about an unknown
  key. Update it on every machine and in CI first.
- **Look at each change of `profile` and `source.overlays` in a pull request.** They decide which rules apply, like the binding.

### Packages

```toml
wiring = ["claude-code"]

[signers]
beacon = "ssh-ed25519 AAAA…"
```

- **`wiring` brings the [packages](adapters.md#packages)** of all adapters that at least one row in `[bind]` of the binding
  names. If none of them has a package for the harness, that is an error. [What is written](commands.md#packages) is
  described with the commands.
- **`[signers]` has exactly one key for each of these packages.** `NAME` is the `name` in `adapter.toml`, which can differ from
  the name that the binding gives the adapter. A key that is missing and one that is not needed are errors.
- **The key is the public key itself,** as in the `.pub` file and as for `adapter check --signer`. If a private key is there
  by mistake, the message does not repeat it. Once the file is pushed, that key is not secret any more: make a new one.
- **Look at each change of `[signers]` in a pull request.** Whoever has the key can put programs on the machine of everybody
  who starts a session in the repository. `upgrade` never writes this file.
- **Without `wiring`,** or with an empty list, no package is read, and `[signers]` is an error.
- Only `upgrade` takes a change of `wiring`. So the first `upgrade` with it also takes the newest commit of the process.
- **`wiring` needs Bahamas `v0.4.0` or newer.** Older versions stop with an error. Update it on every machine and in CI
  first.
- If an installer has already written hooks or skills into the repository, first read
  [Moving from an installer](commands.md#moving-from-an-installer).

## `.bahamas.lock`

Do not edit it. If a merge left conflict marks in it, delete it and run `bahamas upgrade`.

| Key | Meaning |
|---|---|
| `format` | `0` |
| `bahamas` | the version that wrote the lock. Information only: another version alone changes nothing |
| `targets`, `profile`, `tags`, `wiring`, `source`, `params` | the values of the manifest; `profile`, `wiring` and `source.overlays` only if there are any. `signers` is not repeated |
| `source.commit` | the commit that was compiled |
| `process` | name, version and output of the process, and a digest of its files |
| `binding` | name and digest of the binding |
| `overlays` | with `source.overlays`: the digest of each overlay, by its path |
| `adapters` | the digest of each adapter, or `builtin` for one that is part of Bahamas |
| `packages` | with `wiring`: the digest of each package, by the `name` in `adapter.toml` |
| `outputs` | the digest of each compiled file, and of each file of a package |

The digests are SHA-256, in hexadecimal digits:

- **Process:** of `process.toml` and the files it lists, by their paths in the directory of the process. It is the digest
  of what `sha256sum` prints for them, sorted by path.
- **Overlays:** of `overlay.toml` and the files it lists, made in the same way.
- **Binding and adapters:** of the binding file, and of each `adapter.toml`.
- **Packages:** of the [text that is signed](adapters.md#the-text-to-sign).
- **Files of a package:** of their bytes, so a line end counts. `.claude/settings.json` has no digest, because most of it can
  belong to others.
- **Other outputs:** of the file with LF as line end. In `AGENTS.md` only the part that belongs to Bahamas counts, from the
  first marker to the end of the second.
