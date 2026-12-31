# The process source

**Format 0.** It may change until version 1 is declared. The capabilities, their arguments and the
note keys are in the [vocabulary](vocabulary.md). What replaces a placeholder
comes from [adapters](adapters.md), which a [binding](bindings.md) chooses.
[`examples/process`](../../examples/process) uses everything on this page except profiles.
[Overlays](overlays.md) can add to a process.

A process source is a directory with a `process.toml` and the Markdown files it lists. Everything on
this page is checked for the whole source, also for parts that the chosen tags leave out. An error
names the file and the line.

## `process.toml`

```toml
format = 0
name = "example"
version = "1.0.0"
title = "Example process"
output = "EXAMPLE-PROCESS.md"
files = ["process.md"]
tags = ["deploys", "has-plans"]

[roles]
reviewer = "a fresh session or subagent that did not write the change"

[params."review.min_rounds"]
value = "1"
tightens = "up"

[profiles.service]
about = "Something runs after the merge."
tags = ["deploys"]

[profiles.library]
about = "People get a version of it. Nothing is deployed."
tags = []
```

| Key | Meaning |
|---|---|
| `format` | always `0`; another number is an error |
| `name` | a word (see below); it becomes part of file names |
| `version` | a semantic version such as `1.0.0` or `1.0.0-rc.1`, without build metadata |
| `title` | the title of the process |
| `output` | the name of the compiled file; letters, digits and `._-`, starting with a letter or digit and ending in `.md`; not `CLAUDE.md`, `CLAUDE.local.md` or `AGENTS.md`, which belong to the repository |
| `files` | the Markdown files, joined in this order with a blank line between them; paths of `.md` files inside the directory, written with `/` |
| `tags` | every tag that the source may use; optional |
| `roles` | wording for a role that is true in any harness, for `owner`, `coordinator`, `implementer` and `reviewer`; optional |
| `params` | values that the text uses; `tightens` is `up`, `down` or left out, and says in which direction an [overlay](overlays.md) can change the value; optional |
| `profiles` | [kinds of repositories](#profiles), each with an `about` on one line and the `tags` that apply to it; optional |

- An unknown key is an error. Upper and lower case count, so `Name` is an unknown key.
- A **word** starts with a lower-case letter, followed by lower-case letters, digits, `-` and `_`. Names,
  tags, roles, profiles and section ids are words; a parameter name is words joined by dots.
- The title, a role's wording and a parameter's value stand on one line and go into the output as they
  are. The `about` of a profile only appears in messages, and the same rules hold for it. Reading `process.toml`
  rejects a line break or another control character in them, a blank text, and a `{{`, because nothing would replace it.

### Profiles

A profile is a name for a set of tags, so that a repository says what it is and not which rules it wants.

- A repository chooses one with `profile` in its [manifest](manifest.md), or with `--profile`. The tags of the profile
  apply, and those that the repository names itself. It cannot remove a tag of its profile, but it can choose another
  profile.
- **If a process has profiles, a repository has to choose one.** Otherwise a rule that moves behind a tag would silently
  disappear from every repository that has not chosen yet. The error lists the profiles with their `about`. So the first
  version with profiles is a new major version.
- A profile that the process does not have is an error, also if it has none at all.
- The `tags` of a profile have to be in the `tags` of the process. Without `tags`, the profile has none.

## Placeholders

```
{{name key=value key="quoted value" else "text"}}
```

- A placeholder stands on one line. Its parts are separated by blanks. Blanks after `{{` and before `}}`
  are allowed, blanks around `=` are not.
- A bare value consists of ASCII letters, digits and `._/-`. Anything else is quoted. Inside quotes, `\"`
  and `\\` are the only escapes. An argument cannot be empty or given twice.
- `else` comes last, and its text is always quoted: `else "text"` or `else ""`.
- A quoted text cannot contain `{{`, because nothing inside it is substituted.
- `\{{` is a literal `{{`. Placeholders are also replaced in code spans and in code blocks, so a `{{` that
  belongs to an example needs the backslash there too.

| Placeholder | Becomes | `else` |
|---|---|---|
| `tracker.claim` | how to use that capability; the only kind that takes arguments | yes |
| `tracker.name` | the display name of the group's tool | yes |
| `tracker.set_state.note.merge_guard` | a note about a capability, or nothing | yes |
| `tracker.note.fallback` | a note about a group, or nothing | yes |
| `roles.reviewer` | the binding's wording, otherwise the one in `process.toml`; an error if neither has one | no |
| `param.review.min_rounds` | the parameter | no |
| `ref.lifecycle` | the number of the section with that id, such as `§3` | no |

`else` gives the text for the case that there is nothing to substitute: the capability is unavailable, no
tool speaks for the group, or nobody supplies the note. A capability that the binding does not mention
at all is an error, and `else` does not hide it. A note key that starts with `x_` is private to an
organisation and needs no entry in the vocabulary.

## Directives

```markdown
## Ticket lifecycle
<!-- bahamas:section id=lifecycle tags="has-plans" optional-if-unbound needs="tracker.claim" -->

<!-- bahamas:if tags="deploys" -->
…
<!-- bahamas:end -->
<!-- bahamas:optional-if-unbound needs="knowledge.brief" -->
…
<!-- bahamas:end -->
```

- A directive is one line of its own and may be indented. Values are written as in placeholders, so a
  list with a comma needs quotes. `<!-- bahamas:` elsewhere in a line is an error, and so is a line that
  starts with a comment whose first word is `bahamas` but that is not a directive. To show a directive,
  use a code block.
- **`if`** keeps its content when all its `tags` are set.
- **`optional-if-unbound`** drops its content when something it depends on is unavailable: a capability in
  `needs`, or a call or a tool's name in it that has no `else`. A note does not count. Blocks inside are
  resolved first, so what they dropped does not count either. Neither does what an
  [overlay](overlays.md) adds. If the reason is a tool's name and the binding has rows for single capabilities of
  that group but none for the group, compiling warns, because nobody decided that.
- **`section`** stands on the line after a level 2 heading. `id` is required and unique. `tags` and
  `optional-if-unbound` work as for a block, and `needs` requires `optional-if-unbound`.
- Blocks, sections and numbered lists can go on in the next file.
- A section goes up to the next heading of level 1 or 2, or to the end of the block it is in. A block that
  is opened inside a section has to end in it.

## Headings, code blocks and lists

- **A heading** starts at the beginning of a line with one to six `#` and a blank. `#tag` is text. A
  heading that is indented by one to three spaces is an error, because a code host would show it as a
  heading. The underlined form is not recognised, so it does not end a section. The heading of a section
  cannot be empty.
- **A code block** starts with a line of three or more backticks or tildes, which may be indented. It ends
  at a line with at least as many of the same and nothing after them but spaces and tabs. As on a
  code host, a line with backticks at the start and more of them later is a code span. A code block has to
  end in its file, and cannot start on the same line as a list marker.
- **Indentation** is written with spaces outside code blocks. Text that a code host shows as code only
  because it is indented by four spaces is read as normal text.
- **A list item written `1.`** starts a numbered list or continues the one at the same indentation. Blank
  lines and lines that are indented further belong to the list, and any other line ends it. For a code
  block, its first line decides: at the marker's indentation or left of it, the block ends the list.

## What compiling does

In this order:

1. The files are joined. A byte order mark is removed, and all line ends become LF.
2. Blocks and sections that do not apply are dropped, then the directives are removed. [Overlays](overlays.md) add their
   text here.
3. Sections are numbered, as in `## 3. Title`. Headings without a `section` directive keep their text.
4. List items written `1.` are counted. From item 10 on, the marker is wider, so all further lines of the
   item get one more space, including the lists and the code blocks in it.
5. Placeholders are replaced.
6. Every run of blank lines outside code blocks becomes one. The text starts with a line that is not
   blank and ends with one line end.

Lines are never re-wrapped. When a placeholder is replaced:

- A line that held only placeholders, all of which became nothing, is removed.
- A placeholder that became nothing takes one space before it along. At the start of the text, after the
  indentation, a list marker or the marks of a heading, it takes one space after it instead.
- White space at the end of the line is removed.
- Marks around a placeholder that became nothing stay, such as the brackets in `({{tracker.note.fallback}})`.

These are errors:

- a call or a tool's name with nothing to substitute and no `else`, outside an `optional-if-unbound` part;
- a reference to a section that was dropped;
- a list marker or a heading with nothing left after it once the placeholders are replaced;
- an empty or blank text from an adapter for a call or a tool's name;
- a text at the start of a line that would begin a heading, a list item, a quote or a comment, or that would begin
  or end a code block;
- a text with a line break;
- a text with `|` in a line that starts with `|`, because it would add a cell to the table.
