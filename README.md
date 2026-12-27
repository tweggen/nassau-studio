# Process Studio

Write your engineering process once. Give every repository a concrete version that its coding
agents can act on.

> **Status: design stage.** There is nothing to install yet.

## The problem

Teams that work with coding agents end up with process rules copied into `CLAUDE.md`, `AGENTS.md`
and Cursor rules, one repository at a time. The copies drift apart, and each one names specific
tools, so replacing a tracker means editing every repository.

## The idea

Studio keeps four concerns apart:

| Concern | What it is |
|---|---|
| Process | how you work, written in capabilities such as "claim a ticket" or "record a decision" |
| Tools | your tracker, knowledge store and code host |
| Harness | what runs the agents: Claude Code, Cursor, Codex and others |
| Binding | which tool provides which capability; the only place where the names meet |

A compiler combines them into files you check in, and a CI check fails when someone edits those
files by hand. Replacing a tool should mean editing only the binding.

## What is planned

The first phase delivers one static binary with two commands: `studio sync` writes the compiled
files and `studio check` verifies them in CI. It targets `CLAUDE.md`, `AGENTS.md` and
`.cursor/rules/*.mdc`, and publishes the adapter format so that tool vendors can write their own.
Later phases add versioned rollout, multi-repository workspaces and automation after a merge.

Studio ships no process of its own, and it is not a tracker, a knowledge store or a chat client.

The full design, including open risks, is in
[`docs/plan/01-PROCESS-STUDIO.md`](docs/plan/01-PROCESS-STUDIO.md).

## Feedback

Questions and use cases are welcome in [GitHub Issues](https://github.com/tweggen/nassau-studio/issues).
Please open an issue before writing code: there is no code to build on yet, and the contribution
terms are not written.

## Licence

[Apache License 2.0](LICENSE)
