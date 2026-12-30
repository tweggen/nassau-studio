# Writing an adapter

An adapter tells agents how to use one tool. It is one TOML file without any code. Only if your tool also brings hooks
or skills, a signed package comes with it (step 5). This guide writes an adapter for Beacon, an invented ticket tool
with a command line of its own, and uses it in the process of [Getting started](getting-started.md). Work in the same
repository, with its directories `process` and `bindings`. You do not need to know how Bahamas works inside. Every file
and command of steps 2 to 4 is run by a test, exactly as printed. In step 5 the test signs with a key of its own, which
it puts in for `$KEY` and `ssh-ed25519 AAAA…`; the commands that make a key and start the hook are not run.

## 1. Find out what your tool provides

The [vocabulary](reference/vocabulary.md) lists the capabilities by group. Beacon keeps tickets, so it belongs to the group
`tracker`. Provide what the tool really does and leave out the rest: whoever uses the adapter then decides what happens
instead.

- **Another way to the same result is fine**, such as a label for a state that the tool does not have, or a call of its API where the
  command line has no command of its own. The agent has to be able to do it from your text alone.
- **Something that does not give the result is not**, such as a comment "claimed" that other sessions do not look at. Leave
  the capability out.
- **If the tool supports only some values of an argument**, write a `variant` for the others that says in words what to do
  instead. The format cannot mark a single value as unavailable.

## 2. Start with one capability

`adapters/beacon/adapter.toml`:

```toml
format = 0
name = "beacon"
version = "0.1.0"

[group.tracker]
name = "Beacon"

[capability."tracker.claim"]
call = "`beacon take {{arg.ticket}}`"
```

- `group.tracker.name` is what a sentence calls your tool: "Find something to do in Beacon".
- `call` is what the agent should do. It is put into the middle of a sentence, so it has no capital at the start and no full
  stop at the end. A command stands in backticks, and so does a tool of an MCP server. It can also be words, such as "add
  your name to the first line of the file".
- `{{arg.ticket}}` becomes the ticket that the process names, or `<ticket>` for the agent to fill in.

```bash
bahamas adapter check adapters/beacon
```

```text
adapters/beacon/adapter.toml:8: capability."tracker.claim" does not use the argument branch; use it or list it in drops
adapters/beacon is not valid. Defects: 1.
```

The exit code is 1. The vocabulary gives `tracker.claim` a second argument, the branch. Beacon has no place for it, and
`drops` says so.

## 3. Cover the arguments

`adapters/beacon/adapter.toml`:

```toml
format = 0
name = "beacon"
version = "0.1.0"
params = { board = { required = true } }

[group.tracker]
name = "Beacon"
notes = { fallback = "Use the web page of the board {{param.board}} if `beacon` fails." }

[capability."tracker.next"]
call = "`beacon list --board {{param.board}} --free`"

[capability."tracker.claim"]
call = "`beacon take {{arg.ticket}}`"
drops = ["branch"]
notes = { holder = "`beacon show <ticket>` says who holds it." }

[capability."tracker.set_state"]
call = "`beacon move {{arg.ticket}} {{arg.state}}`"
notes = { merge_guard = "Beacon does not know the pull request, so first confirm the merge with {{codehost.merge_state else \"the code host\"}}." }

[[capability."tracker.set_state".variant]]
when = { state = "done" }
call = "`beacon close {{arg.ticket}}`"
```

- **`params`** are values that differ between users, such as the board. A parameter is `required` or has a `default`.
- **`variant`** is another call for certain values of the arguments. Here closing a ticket is a command of its own, and all
  other states use the first call. Check that your tool accepts the values as the vocabulary writes them, such as
  `in_progress`. If it does not, or if a state is a label and the old one has to be removed, write a variant for each.
- **`notes`** say how your tool behaves where that matters: what it verifies, what it refuses, what to do when it fails.
  The vocabulary lists them, such as `tracker.claim.note.holder`; the adapter writes only the last word. A note is one or more complete sentences and is left out where a tool has none.
- **A note appears only where a process asks for it.** The process of Getting started asks for `holder` and `merge_guard`, but
  not for `fallback`, so you will not see that one below. What an agent must know in any case belongs in the `call`.
- **`{{codehost.merge_state}}`** in a note is how to do that with the user's code host, whichever it is. The text after
  `else` stands in if there is none.
- Write the name of your own tool as it is. `{{tracker.name}}` is the tool that speaks for the whole group in the user's
  binding, which can be another one.

```bash
bahamas adapter check adapters/beacon
```

```text
adapters/beacon is valid: beacon 0.1.0.
  tracker: claim, next, set_state
This check only reads the adapter. It does not prove that a call works.
```

The exit code is 0. As the last line says, try the calls yourself: run each command once with your tool.

- **Quotes and special characters:** a value is put in as the process writes it, and nothing is escaped. If your tool needs
  another form, such as `%2F` for `/` in a branch name, say so in words after the command.
- **Other words:** a process says "ticket" and "pull request". If your tool says "issue" or "merge request", say so in the
  call where it could confuse, in brackets after the command.
- **A tool for several groups**, such as a code host with tickets and CI, is one adapter with one `[group.…]` table for each,
  every one with its own `name`.

## 4. Use it

`bindings/beacon.toml`:

```toml
format = 0
name = "beacon"

[adapters]
beacon = "../adapters/beacon"
github = "builtin:github"
notes = "builtin:bare"

[bind]
tracker = "beacon"
codehost = "github"
knowledge = "notes"

[params.beacon]
board = "harbour"

[params.github]
repo = "example/harbour"
```

```bash
bahamas sync --process process --binding bindings/beacon.toml --target claude-md --target agents-md
```

```text
AGENTS.md is written.
HARBOUR-PROCESS.md is written.
```

The exit code is 0, because `CLAUDE.md` already has the line. `HARBOUR-PROCESS.md` now says `beacon take <ticket>` where it said `gh issue edit` before. Read the whole text once as an
agent would: does every sentence still read well, and is it true for your tool?

This process names only some of the capabilities. To see all texts of your adapter, write a throwaway process that names each
capability, each value with a variant and each note, and compile it into another directory with `--out` and `--outputs-only`.

If a process uses a capability that your adapter does not provide, compiling stops and names it. The user of the adapter
then adds a row to the binding, for another tool or, as a decision to do without, `"tracker.link" = "unavailable"`. For the second one the
process has to say what happens then, with [`else` or an optional block](reference/process-source.md#placeholders).

## 5. Add hooks and skills

You can skip this step: most adapters are only text. But an agent can overlook a text, while a hook always runs. For
Claude Code, an adapter can bring hooks and skills in a [package](reference/adapters.md#packages), a directory named
`claude-code` beside `adapter.toml`. This one has a hook that tells each new session which tickets are taken.

`adapters/beacon/claude-code/hooks/beacon-start.sh`:

```bash
#!/usr/bin/env bash
# Tells a new session which tickets are taken. It only reads.
command -v beacon > /dev/null || exit 0
echo "Tickets that somebody has taken in Beacon:"
beacon list --taken
exit 0
```

`adapters/beacon/claude-code/wiring.toml`:

```toml
format = 0
name = "beacon"
version = "0.1.0"
files = ["hooks/beacon-start.sh"]
machine = "The command beacon has to be installed and signed in."

[[hook]]
event = "SessionStart"
matcher = "startup|resume|clear"
run = "hooks/beacon-start.sh"
timeout = 5
```

- **`files`** lists every file of the package except `wiring.toml` and `package.sig`. All of them need LF line ends. A
  `.gitattributes` with the line `* text=auto eol=lf` in your repository keeps them on every system.
- **`version`** is the package's own and not the one in `adapter.toml`.
- **`timeout`** is in seconds. The user waits for the hook, so keep it fast, and let it end with 0 and without a word
  where your tool is not installed.
- **Nothing is substituted in a package.** The hook does not know the parameters of the binding, such as `board`. What
  differs between users has to come from the machine, here from the settings of the command `beacon`.
- **A skill** is a directory `skills/<skill>/` with a `SKILL.md`. Its files are in `files` too, but it needs no
  `[[hook]]`. [`files`](https://github.com/tweggen/nassau-studio/tree/main/examples/adapters/files/claude-code) has one.

Start the hook yourself with your tool, `bash adapters/beacon/claude-code/hooks/beacon-start.sh`, because Bahamas never
does. Then check the adapter again:

```bash
bahamas adapter check adapters/beacon
```

```text
adapters/beacon is valid: beacon 0.1.0.
  tracker: claim, next, set_state
It has a package for claude-code: version 0.1.0, files: 1.
  hook: SessionStart runs hooks/beacon-start.sh
This check only reads the adapter. It does not prove that a call works.
```

The exit code is 0.

### Sign it

A hook is a program that runs on the machine of everybody who uses your adapter. So Bahamas writes a package into a
repository only if it is signed by the key that this repository names. You sign this text:

```bash
bahamas adapter digest adapters/beacon
```

```text
bahamas-package 0
beacon 0.1.0 claude-code
7c42b1f4c3a77e1946761ef3ad6f5e273ca5211f81f4746f4b0352a7977ca98b  hooks/beacon-start.sh
6ae0f3643759a643c150b46440120958616a29a12478b4c61a1b46de822940b9  wiring.toml
```

The exit code is 0. The text has the SHA-256 of each file, so it stands for the whole package.

Make a key only for this purpose, with a passphrase. Write the path for it into the first line. `ssh-keygen` is part of
OpenSSH and has to be version 8.1 or newer.

```bash
KEY=<path of the private key>
ssh-keygen -t ed25519 -C "beacon packages" -f "${KEY:?}"
```

- **Keep the private key** outside of every repository, in a directory that only you can read, and a copy offline.
- **Do not load it into `ssh-agent`,** and do not save its passphrase in a keyring. Otherwise every program that runs
  under your account can sign, a coding agent too.
- **Publish the public key,** the content of the `.pub` file, where your users already trust you, such as your website.
  If it is only beside the package, whoever can exchange one can exchange both. The comment at its end, here
  `beacon packages`, can stay or go.

Then sign the text and put the signature into the package:

```bash
bahamas adapter digest adapters/beacon > package.txt
ssh-keygen -Y sign -n bahamas-package -f "$KEY" package.txt
mv package.txt.sig adapters/beacon/claude-code/package.sig
```

Use a shell that does not change the text on its way into the file, such as `bash`, on Windows Git Bash. You can delete
`package.txt` now. `package.sig` is not secret and is checked in with the package. Verify it with the public key:

```bash
bahamas adapter check adapters/beacon --signer "ssh-ed25519 AAAA…"
```

```text
adapters/beacon is valid: beacon 0.1.0.
  tracker: claim, next, set_state
It has a package for claude-code: version 0.1.0, files: 1.
  hook: SessionStart runs hooks/beacon-start.sh
  package.sig is a valid signature by the key SHA256:….
This check only reads the adapter. It does not prove that a call works.
```

The exit code is 0. Without a valid signature it is 1, so with `--signer` this is also the check for your CI. Without
`--signer`, the command does not look at the signature.

- **The signature says** that your key was used for exactly these files, under this name, version and harness.
- **It does not say** that the hook is harmless or that somebody has read it. So look at the files before you sign, in a
  fresh clone and not where an agent is working.
- **Each new version of the package needs a new signature,** and so does any other change of it. Raise `version` with
  each change, so that `upgrade` can tell your users when they get an older one. A change in `adapter.toml` needs no
  signature, unless it changes the `name`.

### What your users do

They need your adapter in the repository of their process, with its directory `claude-code` as it is, and a
[manifest](getting-started.md#6-use-the-process-in-several-repositories) in each repository that uses it. There they add
this above `[source]`, with your public key:

```toml
wiring = ["claude-code"]

[signers]
beacon = "ssh-ed25519 AAAA…"
```

The next `bahamas upgrade` writes the hook and its entry in the settings of Claude Code, and prints what `machine` says.
The reference describes [the manifest](reference/manifest.md#packages) and
[what is written](reference/commands.md#packages). If an installer of yours has written the same hooks before, your users
first have to [move away from it](reference/commands.md#moving-from-an-installer).

## Before you publish it

- `bahamas adapter check` exits with 0, and with a package also when `--signer` names your public key.
- Every call has been tried with the version of the tool that you name in your documentation.
- No text contains a secret, a name from your organisation or a path of your machine; such things are parameters.
- A change that breaks a binding, such as a new required parameter or a capability you no longer provide, raises the first
  number of `version` in `adapter.toml`, or the second one as long as the first is 0.

The reference for everything in the file is [Adapters](reference/adapters.md). The format has version 0 and can still change.
Two complete ones to learn from:
[`github`](https://github.com/tweggen/nassau-studio/blob/main/internal/adapter/builtin/github/adapter.toml), which serves three
groups, and [`files`](https://github.com/tweggen/nassau-studio/blob/main/examples/adapters/files/adapter.toml), which describes
files instead of a program.
