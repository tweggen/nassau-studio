# Adapters

**Format 0.** It may change until version 1 is declared. The capabilities, their arguments and the
note keys are in the [vocabulary](vocabulary.md).

An adapter says how one tool provides capabilities. It is a directory with an `adapter.toml`. It is
data: nothing in it is executed. [`examples/adapters/files`](../../examples/adapters/files/adapter.toml)
is a complete one.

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
| `group.<group>` | required for every group the adapter provides a capability of, and not allowed for another |
| … `name` | how a sentence names the tool in the role of this group; required |
| … `notes` | notes about the tool in the role of this group; optional |
| `capability."<capability>"` | a capability the adapter provides; at least one |
| … `call` | how to use it; required |
| … `drops` | the arguments that the tool cannot take, so that nobody wonders where they went; optional |
| … `notes` | notes about how the tool behaves here; optional |
| … `variant` | another `call` for the case that all arguments in `when` have the given values; optional |

- An unknown key is an error.
- Every argument of a capability is used in a call, used in a `when` or listed in `drops`.
- `when` cannot be empty, and neither can a value in it. Two variants that could match the same call are an error; they need an argument
  for which they name different values. A variant compares with what the source writes, so an argument
  that the source leaves out matches no variant.
- A note appears only where a process asks for it.
- A note key that starts with `x_` is private to an organisation. Any other has to be in the vocabulary.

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

## Checking an adapter

```
bahamas adapter check DIR
```

`DIR` can also be `builtin:NAME`. The exit code is 0 if the adapter is valid, 1 if it has defects, which are
listed with their lines, and 2 if there is no adapter to check. The list of private notes is for information.
The check only reads the adapter. It does not prove that a call works.

## Built-in adapters

| Name | Provides | Parameters |
|---|---|---|
| [`bare`](../../internal/adapter/builtin/bare/adapter.toml) | `knowledge` through a Markdown file, except `brief` and `import_document` | `file`, by default `docs/DECISIONS.md` |
| [`git`](../../internal/adapter/builtin/git/adapter.toml) | `workspace` through `git worktree` | `remote`, by default `origin`; `branch`, by default `main`; `worktree`, the directory up to the ticket, by default `../<repo>-` |
| [`github`](../../internal/adapter/builtin/github/adapter.toml) | `tracker`, `codehost` and `ci` through the command `gh` | `repo`, required, such as `owner/name` |
