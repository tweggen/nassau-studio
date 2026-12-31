# Overlays

**Format 0.** It may change until version 1 is declared.

An overlay adds rules to a [process](process-source.md) for the repositories that choose it. It can add text at the
end of a section, add sections of its own, and make a parameter stricter. **It can neither delete nor change a rule:**
the format has no way to say so, and Bahamas [compares the result](#what-is-compared) with the process alone.

An overlay is a directory in the repository of the process. A repository chooses it with
[`source.overlays`](manifest.md#bahamastoml) in its manifest, or with [`--overlay`](commands.md#without-a-manifest).
[`examples/overlays/security`](../../examples/overlays/security) is a complete one. A repository does not need an
overlay for rules of its own: it writes them in its `CLAUDE.md` or `AGENTS.md`.

## `overlay.toml`

```toml
format = 0
name = "roadmap"
process = "example"
files = ["roadmap.md"]

[params]
"review.min_rounds" = "2"
```

| Key | Meaning |
|---|---|
| `format` | always `0`; another number is an error |
| `name` | a [word](process-source.md#processtoml). A repository cannot use two overlays with the same name |
| `process` | the `name` of the process that it belongs to, without a version |
| `files` | the Markdown files, as in `process.toml`. They can only be left out if there are `params` |
| `params` | stricter values for parameters of the process; optional |

- An unknown key is an error. Upper and lower case count, so `Name` is an unknown key.
- **A parameter** can only be changed if the process says in which direction it `tightens`, and if both values are whole
  numbers, written with digits only. A value that is equal or looser is an error. If two overlays change the same
  parameter, the stricter value wins.

## The text

```markdown
<!-- bahamas:add to=lifecycle -->
- **A plan is a file** in `docs/roadmap/`. Its ticket names it: {{tracker.comment}}.
<!-- bahamas:end -->

## Code hygiene
<!-- bahamas:section id=code-hygiene -->

Remove what nobody uses any more.
```

A file consists of parts, which are `add` blocks and sections. Only blank lines can stand between them. Each file is
read on its own, so a part ends in the file where it starts.

- **`add`** puts its content at the end of the section of the process that `to` names. It cannot name a section of an
  overlay. If the process has no such section any more, that is an error.
- **A section** has exactly one heading of level 2, the one with the `section` directive. Sections of overlays come
  after the last numbered section of the process and the block around it, before the next heading of level 1 or 2
  without a number, if there is one. They get the next numbers. An id that the process or another overlay uses is an
  error.
- **Everything that a process source can have** is allowed inside: placeholders, blocks, and code. Tags are those of the
  process. `ref` can name a section of the process or of the same overlay. The process cannot refer to an overlay.
- **The order of the overlays has no meaning.** They apply in the order of their names.
- **A list item written `1.`** at the start of an addition goes on with the numbers of a list at the end of the section.

**If the section of an `add` is left out,** the addition is left out too. If the reason is a tool that is unavailable,
there is a warning. A tag is a decision and gives none.

**What an addition needs counts only for the addition.** A call or a tool's name with nothing to substitute is an
error, unless it has an `else` or stands in an `optional-if-unbound` part inside of the overlay. An optional section
of the process does not disappear because an addition uses a tool that is unavailable.

## Each part stands alone

Markdown lets text reach beyond itself: a comment that is not closed hides what follows, and text that is indented
becomes a part of the item before it. So these rules hold for each part, besides those for a [process
source](process-source.md#headings-code-blocks-and-lists):

- It starts at the left margin. Bahamas puts a blank line before and after it.
- Outside of code it has no HTML and no comments, except directives. Write `\<` for a `<` before a letter that is only
  text. A link such as `<https://example.com>` is allowed.
- It defines no link target, such as `[name]: https://example.com`, and no footnote. Write the target into the link.
- It has no other heading of level 1 or 2, also not in a list item or a quote, or made by a line of `=` or `-` below a
  text. A line `---` therefore needs a blank line before it.
- Blocks and code blocks end in the part where they start. The last line of a code block is indented like the first
  one, and no line between them is indented less.
- A code block in a list item is indented like the text of the item, or up to three spaces more. Do not start one on
  the line of a list marker or in a quote.
- A code span ends on the line where it starts, and in a table in the same cell. Write `` \` `` for a backtick that
  starts none.
- A link such as `https://example.com` ends before a backtick or a backslash.
- Outside of code blocks it has no tabs. It has no control characters, and none that turn the direction of the text
  around.

The rules are checked twice: for the text as it is written, also for blocks that the tags leave out, and for the
compiled text, with what the adapters and the binding put into it. In doubt a line is an error.

## What is compared

`upgrade`, `sync` and the full `check` compile the process a second time, without the added text and with the same
parameters. Each line of that result has to be in the output, unchanged and in the same order, once the lines of the
overlays are taken out. Blank lines around an addition do not count. If something differs, the error names the first
such line.

This can also happen to a correct overlay, if the section it adds to ends with the block around it and the text goes
on after that block: with an item of the same numbered list, a line that is indented, the next row of a table, or a
line of `=` or `-`. Nothing can be added to such a section. Change the process so that the section ends at a heading.

**Neither check knows what a rule means.** Whether an addition contradicts the process is a question for the review of
the overlay. Its text goes into every repository that chooses it, and some of these may be public.
