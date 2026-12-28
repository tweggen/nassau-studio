# Writing an adapter

An adapter tells agents how to use one tool. It is one TOML file without any code. This guide writes one for Beacon, an
invented ticket tool with a command line of its own, and uses it in the process of [Getting started](getting-started.md).
Work in the same repository, with its directories `process` and `bindings`.
You do not need to know how Bahamas works inside. Every file and command here is run by a test, exactly as printed.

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

## Before you publish it

- `bahamas adapter check` exits with 0.
- Every call has been tried with the version of the tool that you name in your documentation.
- No text contains a secret, a name from your organisation or a path of your machine; such things are parameters.
- A change that breaks a binding, such as a new required parameter or a capability you no longer provide, raises the first
  number of `version`, or the second one as long as the first is 0.

The reference for everything in the file is [Adapters](reference/adapters.md). The format has version 0 and can still change.
Two complete ones to learn from:
[`github`](https://github.com/tweggen/nassau-studio/blob/main/internal/adapter/builtin/github/adapter.toml), which serves three
groups, and [`files`](https://github.com/tweggen/nassau-studio/blob/main/examples/adapters/files/adapter.toml), which describes
files instead of a program.
