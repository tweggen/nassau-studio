# Bindings

**Format 0.** It may change until version 1 is declared.

A binding says which [adapter](adapters.md) provides each capability. It is one TOML file and the only place
where a process and its tools meet. Two complete ones are in [`examples/bindings`](../../examples/bindings).

```toml
format = 0
name = "example"

[adapters]
github = "builtin:github"
notes = "../adapters/notes"

[bind]
tracker = "github"
codehost = "github"
ci = "github"
knowledge = "notes"
"knowledge.brief" = "unavailable"
deployment = "unavailable"

[params.github]
repo = "example/project"

[targets.claude-md.roles]
reviewer = "a subagent with a fresh context that only reads"
```

| Key | Meaning |
|---|---|
| `format` | always `0`; another number is an error |
| `name` | a word: a lower-case letter, followed by lower-case letters, digits, `-` and `_` |
| `adapters` | the adapters by the name this file uses for them, which is a word other than `unavailable`; `builtin:NAME`, or a directory relative to this file, written with `/` |
| `bind` | who provides a group or a single capability: a name from `adapters`, or `unavailable` |
| `params.<name>` | the parameters of the adapter with that name in `adapters` |
| `targets.<target>.roles` | wording for a role in one target: `claude-md`, `agents-md` or `cursor-rules` |

- An unknown key is an error. So are a parameter that the adapter does not declare, a required one that is
  missing, and a defect in any adapter of `adapters`, also in one that no row uses.
- Upper and lower case count in keys, so `Name` is an unknown key.
- A parameter's value and a role's wording are not blank, stand on one line and cannot contain `{{`.

## Rows

- **A group row** such as `tracker = "github"` covers the capabilities that the adapter provides. It also makes
  the adapter speak for the group: it supplies `{{tracker.name}}` and the group's notes.
- **A capability row** such as `"knowledge.brief" = "…"` wins over the group row for that capability. The
  capability's notes come from the same adapter as its call.
- **`unavailable`** is a decision: the process does without. What the source then does is described
  [there](process-source.md#placeholders).
- **A capability that the source uses and no row covers is an error.** That includes one that the adapter in the
  group row does not provide. The message names the missing row. The same goes for a note about such a capability,
  and for the name and the notes of a group without any row. An optional part is checked even if it is dropped;
  only a part that the chosen tags leave out is not.
- **Only capability rows, no group row:** nobody speaks for the group, so its name and its notes are
  unavailable. Compiling warns when a part of the source is dropped for that reason.
- **`workspace` needs no group row.** The built-in `git` adapter provides it, with its default parameters. To
  change those, put `git = "builtin:git"` in `adapters`, `workspace = "git"` in `bind` and the values in
  `params.git`.

## Roles

A role's wording comes from the section of the target that is compiled, otherwise from the process. The
section belongs to a target and not to a harness, because many harnesses read the same `AGENTS.md`. Wording in
`targets.agents-md` therefore has to be true in all of them and should name no model and no agent type. Usually
the section is not needed. Bahamas cannot check this.
