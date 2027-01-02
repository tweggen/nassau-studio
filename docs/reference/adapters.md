# Adapters

**Format 0.** It may change until version 1 is declared. The capabilities, their arguments and the
note keys are in the [vocabulary](vocabulary.md).

An adapter says how one tool provides capabilities. It is a directory with an `adapter.toml`. That file is
data: nothing in it is executed. [`examples/adapters/files`](../../examples/adapters/files/adapter.toml)
is a complete one. An adapter can also have [packages](#packages) with hooks and skills, which are programs.

```toml
format = 0
name = "github"
version = "0.1.0"
params = { repo = { required = true } }

[group.tracker]
name = "GitHub Issues"
notes = { fallback = "Use `gh api` if `gh issue` fails." }

[capability."tracker.set_state"]
call = "`gh issue edit {{arg.ticket}} --repo {{param.repo}} --add-label {{arg.state}}`"
drops = []
notes = { merge_guard = "GitHub Issues does not check the pull request, so first confirm the merge with {{codehost.merge_state}}." }

[[capability."tracker.set_state".variant]]
when = { state = "done" }
call = "`gh issue close {{arg.ticket}} --repo {{param.repo}}`"
```

| Key | Meaning |
|---|---|
| `format` | always `0`; another number is an error |
| `name` | a word: a lower-case letter, followed by lower-case letters, digits, `-` and `_`; not `unavailable` |
| `version` | a semantic version such as `1.0.0` or `1.0.0-rc.1`, without build metadata |
| `params` | values that the binding sets, each either `required = true` or with a `default` that is not blank |
| … `detect` | where `bahamas init` [finds the value](#parameters-that-init-finds): `remote-path` or `default-branch`; optional |
| `group.<group>` | required for every group the adapter provides a capability of, and not allowed for another |
| … `name` | how a sentence names the tool in the role of this group; required |
| … `notes` | notes about the tool in the role of this group; optional |
| `capability."<capability>"` | a capability the adapter provides; at least one |
| … `call` | how to use it; required |
| … `drops` | the arguments that the tool cannot take, so that nobody wonders where they went; optional |
| … `notes` | notes about how the tool behaves here; optional |
| … `variant` | another `call` for the case that all arguments in `when` have the given values; optional |

- An unknown key is an error. Upper and lower case count, so `Name` is an unknown key.
- `variant` is a list of tables. Each one starts with double brackets as above, also if there is only one. With single
  brackets it is an error. An inline array, `variant = [{ … }]`, is the same list.
- Every argument of a capability is used in a call, used in a `when` or listed in `drops`.
- `when` cannot be empty, and neither can a value in it. Two variants that could match the same call are an error; they need an argument
  for which they name different values. A variant compares with what the source writes, so an argument
  that the source leaves out matches no variant.
- A note appears only where a process asks for it.
- A note key that starts with `x_` is private to an organisation. Any other has to be in the vocabulary.

## Parameters that `init` finds

A parameter such as `branch = { default = "main", detect = "default-branch" }` can be read from a checkout.
[`bahamas init`](commands.md#starting-in-a-repository) does that and asks no server. Nothing else looks at `detect`.

| Value | Finds |
|---|---|
| `remote-path` | the path in the address of the remote `origin`, without `.git`, such as `example/project`. The address has to be one with `https://` or SSH; the path can have any number of parts |
| `default-branch` | the branch that `refs/remotes/origin/HEAD` names. A clone has it, many other checkouts do not; `git remote set-head origin --auto` sets it |

- Both only find names of ASCII letters, digits, `.`, `_`, `-` and `/`, because they become part of commands and others can have chosen them.
- `detect` needs Bahamas `v0.5.0` or newer. Older versions stop with an error about an unknown key.

## Texts

A text stands on one line and does not start or end with white space. Placeholders are written as in a [process source](process-source.md#placeholders),
including `\{{` for a literal `{{`.

| Text | May use |
|---|---|
| `name` | the adapter's parameters, such as `{{param.repo}}` |
| `call` | the adapter's parameters, the arguments of this capability, such as `{{arg.ticket}}`, and the name of any group, such as `{{tracker.name}}` |
| a note | the adapter's parameters, the name of any group, and any capability, such as `{{codehost.merge_state}}` |

- **`{{arg.ticket}}`** becomes the value that the source gives, or `<ticket>` if it gives none, which leaves
  it to the reader. Other text in angle brackets is literal and also for the reader.
  A value arrives as the source writes it. Nothing is escaped for a shell, so quotes around `{{arg.title}}` do
  not protect a title that contains quotes itself.
- **`{{param.repo}}`** is the adapter's own parameter. A process source cannot use it.
- **`{{tracker.name}}`** is the name of the tool that the binding has for that group, not necessarily this one. An adapter
  that means itself writes its name as it is.
- **`{{codehost.merge_state}}`** in a note is how to use that capability in the same binding. It takes the
  capability's arguments as in a process source, such as `{{codehost.merge_state pr=12}}`, and a required
  one has to be given.
- **`else "text"`** is allowed for a tool's name and a capability, and stands in when the binding has nothing
  for it. As in a source, it does not hide a capability or a group that the binding does not mention at all.
- **Without `else`** and with nothing to substitute, a note disappears as if the adapter did not have it. A
  call cannot disappear, so there it is an error, also when a note uses that call. Give an `else` in a call that names another group.
- A call cannot use another capability, and nothing can use a note, so substitution never goes in circles.

## Packages

A package has the hooks and skills that belong to an adapter, for one harness. It is a directory beside `adapter.toml`
with the name of the harness and a `wiring.toml` in it. The only harness so far is `claude-code`, for Claude Code.

`upgrade`, `sync` and `check` read it only if the [manifest](manifest.md#packages) asks for that with `wiring`, and
[write it into the repository](commands.md#packages).

```
adapter.toml
claude-code/wiring.toml
claude-code/package.sig
claude-code/hooks/<file>
claude-code/skills/<skill>/<path>
```

```toml
format = 0
name = "beacon"
version = "1.4.0"
files = [
  "hooks/beacon-common.sh",
  "hooks/beacon-start.sh",
  "skills/beacon-import/SKILL.md",
]
generates = [".beacon/briefing.md", ".beacon/.beacon-*.tmp"]
machine = "The command beacon has to be installed and signed in."

[[hook]]
event = "SessionStart"
matcher = "startup|resume|clear"
run = "hooks/beacon-start.sh"
timeout = 20
```

| Key | Meaning |
|---|---|
| `format` | always `0`; another number is an error |
| `name` | the `name` in `adapter.toml` |
| `version` | the version of the package, a semantic version of its own, without build metadata |
| `files` | every file of the package except `wiring.toml` and `package.sig`; at least one |
| `generates` | files that the hooks write into the repository and that must not be committed, relative to its root; optional. A path can end with `*.tmp` |
| `machine` | one line about what a machine needs besides; optional |
| `hook` | a program that the harness runs; optional, a package can have only skills |
| … `event` | `SessionStart`, `UserPromptSubmit` or `PreToolUse` |
| … `matcher` | on which of these events, as in Claude Code; optional. What it means is not checked |
| … `run` | one of `files`, below `hooks/`; it is run by `bash` |
| … `timeout` | whole seconds, from 1 to 60; required, because a hook makes the user wait |

- An unknown key is an error. Upper and lower case count, so `Name` is an unknown key.
- **`hook` is a list of tables.** Each one starts with `[[hook]]`, also if there is only one. `[hook]` is an error. An inline
  array, `hook = [{ … }]`, is the same list.
- **A file is `hooks/<file>` or `skills/<skill>/<path>`.** A path has only the letters `A` to `Z` and `a` to `z`, digits, `.`, `-`, `_`
  and `/`. No part of it starts or ends with a dot.
- **No name can be one that Windows reserves for a device,** because nobody could check out such a file there: `con`, `prn`,
  `aux`, `nul`, `com1` to `com9` and `lpt1` to `lpt9`, in any spelling of upper and lower case, also with an extension such
  as `nul.sh`. This is a rule for the `name` of the package and for each part of a path in `files` and in `generates`.
- **A file in `hooks/` cannot be named `wiring.toml` or `package.sig`,** in any spelling of upper and lower case.
- **A skill needs a `SKILL.md`,** spelled like this.
- **A file in `hooks/` needs no `[[hook]]`,** because scripts can include each other. The same `run` with the same `event` and
  `matcher` twice is an error.
- **A path in `generates`** follows the same rules for characters, but its parts can start with a dot. It cannot be `.git`
  or in a directory of that name. It also cannot name what has to be checked in, in any spelling of upper and lower case:
  `.bahamas.toml`, `.bahamas.lock`, `.gitignore`, `.gitattributes`, `.claude/settings.json`, `.claude/hooks`,
  `.claude/skills`, anything below these two, or `.claude` as a whole.
- **A path in `generates` can end with `*.tmp`,** for temporary files whose names nobody knows in advance. The `*` means
  what it means in `.gitignore`: any characters except `/`. It can stand only there and only once, `.tmp` has to be in lower
  case, and the path needs a directory: `.beacon/.beacon-*.tmp` and `.beacon/*.tmp` are right, `.beacon-*.tmp` and
  `.beacon/beacon-*` are errors. So the line in `.gitignore` cannot hide a file that Bahamas writes for
  a package. **This needs Bahamas `v0.6.0` or newer.** Older versions stop with an error about other characters, but only in a
  repository with `wiring`, and in `adapter check` and `adapter digest`.
- **Two paths that differ only in upper and lower case** are an error in both lists, also if only their directories do.
  Some systems take them for the same file.
- **Each file has to exist, and there can be no other.** None can be a symbolic link, nor can the directory of the package.
  Empty directories are not reported, because only the files count.
- **The files and `wiring.toml` are text** in UTF-8 with LF line ends. For LF on every system, the repository needs a
  `.gitattributes` with a line such as `* text=auto eol=lf`. The files cannot start with a byte order mark.
- **Two kinds of characters in them are errors,** because they can hide text from the person who signs: control characters
  other than tab and LF, and characters that change the direction of text.
- **`machine` and `matcher`** are left out or have a text: they cannot be empty or blank, or contain a line break, another
  control character, a character that changes the direction of text, also not as an escape such as `\u202E`, or `{{`. Nothing is
  substituted in a package, so `{{` would stay as it is.
- **`package.sig`** is the [signature](#the-signature). If it is there, it has to be a regular file. `adapter check --signer`
  verifies it, and so does every command that writes or compares a package. Without `--signer`, `adapter check` does not.
- A directory with a `wiring.toml` and another name than that of a harness is an error, and so is `claude-code` without a
  `wiring.toml`. Any other directory beside `adapter.toml` is ignored.

## Checking an adapter

```
bahamas adapter check DIR [--signer "KEY"]
```

`DIR` can also be `builtin:NAME`. The exit code is 0 if the adapter and all its packages are valid, 1 if there are
defects, which are listed with their lines, and 2 if there is no adapter to check or a file cannot be read. The list of private notes is for
information. The check only reads the adapter and names the packages that it finds. It runs nothing, and it does not prove
that a call or a hook works.

## The text to sign

```
bahamas adapter digest DIR [--harness NAME]
```

This prints the text that a signature of a package is made for, and nothing else:

```
bahamas-package 0
beacon 1.4.0 claude-code
<SHA-256>  hooks/beacon-common.sh
<SHA-256>  hooks/beacon-start.sh
<SHA-256>  skills/beacon-import/SKILL.md
<SHA-256>  wiring.toml
```

- The first line has the format, and the second the name, the version and the harness. Then comes a line for `wiring.toml` and
  each of `files`, sorted by the bytes of the path. Every line ends with LF.
- From the third line on, `sha256sum -c` in the directory of the package can check it.
- `--harness` is needed only if the adapter has several packages.
- If `adapter check` would find a defect, or there is no package, nothing is printed on the standard output, the
  message goes to the standard error and the exit code is 2. A built-in adapter has no package.

## The signature

`package.sig` is an SSH signature of the text above, for the namespace `bahamas-package`. `ssh-keygen` makes it, from
OpenSSH 8.1 or newer. [Writing an adapter](../writing-an-adapter.md#5-add-hooks-and-skills) goes through this with an
example, and says how to keep the key.

```bash
bahamas adapter digest DIR > package.txt
ssh-keygen -Y sign -n bahamas-package -f <private key> package.txt
```

The second command writes `package.txt.sig`. Its content is what `package.sig` has to have. The text has to reach `ssh-keygen`
byte for byte, so do not use a shell that changes line ends or the encoding.

```bash
bahamas adapter check DIR --signer "ssh-ed25519 AAAA…"
```

This verifies the signature of every package of the adapter, in addition to the other checks:

- **`KEY` is the public key itself,** as it stands in the `.pub` file: `ssh-ed25519`, a space and the base64. A comment after
  another space is ignored. It is not the name of a file. Other types of keys are not supported, nor are keys on a hardware token
  (`sk-ssh-ed25519@openssh.com`).
- **A signature that is missing or not valid is a defect** of the package, so the exit code is 1. Not valid means: by
  another key, for another namespace, or for other files or another name, version or harness.
- **A package with another defect is not verified.** Its signature is looked at when the other defects are gone.
- **If there is nothing to verify, the exit code is 2:** the adapter has no package, or it is a built-in one. It is also 2 if `KEY`
  cannot be read as a key.
- **A valid signature shows that this key was used for these bytes.** It does not show that somebody has read them.

`package.sig` is checked in, so nothing else can be in it. It has the lines that `ssh-keygen` writes, with base64 between the
first and the last, and nothing before or after them. Lines end with LF, also the last one. The format has version 1, the reserved
field is empty, and the hash is `sha512` or `sha256`. The file has at most 4096 bytes.

## Built-in adapters

| Name | Provides | Parameters |
|---|---|---|
| [`bare`](../../internal/adapter/builtin/bare/adapter.toml) | `knowledge` through a Markdown file, except `brief` and `import_document` | `file`, by default `docs/DECISIONS.md` |
| [`git`](../../internal/adapter/builtin/git/adapter.toml) | `workspace` through `git worktree` | `remote`, by default `origin`; `branch`, the main branch, by default `main`, found by `init`; `worktree`, the directory up to the ticket, by default `../<repo>-` |
| [`github`](../../internal/adapter/builtin/github/adapter.toml) | `tracker`, `codehost` and `ci` through the command `gh` | `repo`, required, such as `owner/name`; found by `init` |
