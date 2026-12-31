<!-- Generated from internal/vocab/vocabulary.toml. Do not edit; run: go test ./internal/vocab -update -->

# The vocabulary

**Format 0.** It may change until version 1 is declared.

These are the capabilities that a [process](process-source.md) can name and an [adapter](adapters.md) can provide. A
process writes `{{tracker.claim ticket=12}}` for a capability, `{{tracker.name}}` for the name of the tool and
`{{tracker.claim.note.holder}}` for a note.

- An argument takes any text unless its values are listed. All arguments are optional unless marked as required.
- A note says how the tool behaves. It is one or more complete sentences, and an adapter leaves out what does not apply.
  In `adapter.toml` its key is the last word, such as `holder`.
- A new note key is a minor change of the vocabulary. A capability or an argument that is added, removed or changed is a
  major one.

## `ci`

Where checks run.

| Notes about the tool | Says |
|---|---|
| `ci.note.fallback` | What to use when the CI system's normal interface fails. |

### `ci.runs`

List the latest runs of a branch.

| Argument | Values |
|---|---|
| `branch` | any text |

### `ci.status`

See the checks of a pull request.

| Argument | Values |
|---|---|
| `pr` | any text |

## `codehost`

Where the repository and its pull requests live.

| Notes about the tool | Says |
|---|---|
| `codehost.note.fallback` | What to use when the code host's normal interface fails. |

### `codehost.delete_branch`

Delete a branch on the code host.

| Argument | Values |
|---|---|
| `branch` | any text |

### `codehost.merge_state`

See whether a pull request is open, merged or closed.

| Argument | Values |
|---|---|
| `pr` | any text |

| Notes | Says |
|---|---|
| `codehost.merge_state.note.before_push` | How to make a push depend on the pull request still being open. |

### `codehost.open_pr`

Open a pull request.

| Argument | Values |
|---|---|
| `branch` | any text |
| `title` | any text |

## `deployment`

Where the software runs.

### `deployment.live_revision`

Find out which revision is deployed.

## `knowledge`

Where decisions, rules and findings are kept with their reasons.

| Notes about the tool | Says |
|---|---|
| `knowledge.note.fallback` | What to use when the knowledge store fails. |

### `knowledge.ask`

Search for the reason behind something.

| Argument | Values |
|---|---|
| `question` | any text |

### `knowledge.brief`

Get what is known about the part of the repository in hand.

| Argument | Values |
|---|---|
| `path` | any text |

| Notes | Says |
|---|---|
| `knowledge.brief.note.delivery` | How the briefing reaches a session that did not ask for it. |

### `knowledge.import_document`

Take over what a document in the repository says.

| Argument | Values |
|---|---|
| `path` | any text |

| Notes | Says |
|---|---|
| `knowledge.import_document.note.trigger` | How a session learns that an imported document has changed. |

### `knowledge.record_convention`

Record a standing rule.

| Argument | Values |
|---|---|
| `authority` | `stated`, `derived` |
| `component` | any text |
| `polarity` | `requires`, `prohibits` |
| `text` | any text |

### `knowledge.record_finding`

Record something that another session would need to know.

| Argument | Values |
|---|---|
| `component` | any text |
| `text` | any text |

### `knowledge.retire_rule`

Withdraw a recorded rule.

| Argument | Values |
|---|---|
| `rule` | any text |

| Notes | Says |
|---|---|
| `knowledge.retire_rule.note.replacing` | What happens to an old rule when a new one says that it replaces it. |

## `tracker`

Where work is recorded and assigned.

| Notes about the tool | Says |
|---|---|
| `tracker.note.fallback` | What to use when the tracker's normal interface fails. |
| `tracker.note.shaping` | Where a ticket waits that a human still has to shape. |

### `tracker.claim`

Take a ticket, so that no other session works on it.

| Argument | Values |
|---|---|
| `branch` | any text |
| `ticket` | any text |

| Notes | Says |
|---|---|
| `tracker.claim.note.holder` | How to see who holds a ticket. |
| `tracker.claim.note.unshaped` | What happens to an attempt to claim a ticket that a human still has to shape. |

### `tracker.comment`

Add a comment to a ticket.

| Argument | Values |
|---|---|
| `text` | any text |
| `ticket` | any text |

### `tracker.file`

Create a ticket. The value triage is for one that a human still has to shape.

| Argument | Values |
|---|---|
| `shaping` | `ready`, `triage` |
| `title` | any text |

### `tracker.link`

Record how two tickets relate.

| Argument | Values |
|---|---|
| `other` | any text |
| `relation` | `depends_on`, `relates_to`, `caused_by` |
| `ticket` | any text |

### `tracker.next`

Find the ticket to work on next.

### `tracker.read`

Read a ticket with its comments.

| Argument | Values |
|---|---|
| `ticket` | any text |

### `tracker.release`

Give a claimed ticket back, or hand it to another session.

| Argument | Values |
|---|---|
| `ticket` | any text |

### `tracker.set_state`

Move a ticket to another state.

| Argument | Values |
|---|---|
| `state` | `in_progress`, `review`, `done`, `blocked`; required |
| `ticket` | any text |

| Notes | Says |
|---|---|
| `tracker.set_state.note.merge_guard` | What the tracker verifies before it accepts done. |

## `workspace`

The checkouts on the machine an agent works on.

### `workspace.create_worktree`

Create a separate checkout for one ticket.

| Argument | Values |
|---|---|
| `branch` | any text |
| `ticket` | any text |

### `workspace.main_branch`

The name of the branch that work is merged into, such as `main`. It stands inside other commands, as in `origin/{{workspace.main_branch}}`, so an adapter gives it without code marks.

### `workspace.remove_worktree`

Remove the checkout of a finished ticket.

| Argument | Values |
|---|---|
| `ticket` | any text |

## Roles

A process writes `{{roles.reviewer}}`. The wording comes from the process or the binding, not from an adapter.

| Role | Meaning |
|---|---|
| `coordinator` | The session the owner talks to; hands out work and judges the results. |
| `implementer` | Makes one change. |
| `owner` | Decides scope, approves plans and merges. |
| `reviewer` | Judges a change without having written it. |
