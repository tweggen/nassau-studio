# Bahamas

Write your engineering process once. Give every repository a concrete version that its coding
agents can act on.

> **Status: early development.** The [releases](https://github.com/tweggen/nassau-studio/releases) are signed from `v0.4.0`
> on. The formats may still change.

## The problem

Teams that work with coding agents end up with process rules copied into `CLAUDE.md`, `AGENTS.md`
and Cursor rules, one repository at a time. The copies drift apart, and each one names specific
tools, so replacing a tracker means editing every repository.

## The idea

Bahamas keeps four concerns apart:

| Concern | What it is |
|---|---|
| Process | how you work, written in capabilities such as "claim a ticket" or "record a decision" |
| Tools | your tracker, knowledge store and code host |
| Harness | what runs the agents: Claude Code, Cursor, Codex and others |
| Binding | which tool provides which capability; the only place where the names meet |

A compiler combines them into files you check in, and a CI check fails when someone edits those
files by hand. Replacing a tool should mean editing only the binding.

## Start here

Bahamas is one static binary.

| Command | What it does |
|---|---|
| `bahamas init` | brings a process into an existing repository, with a prompt for an agent that divides the old instructions |
| `bahamas upgrade` | compiles the newest version of the process |
| `bahamas sync` | writes the compiled files again |
| `bahamas check` | verifies them, also in CI |
| `bahamas explain` | says where a line comes from, and what was left out |
| `bahamas adapter check` | checks an adapter |

It writes for `CLAUDE.md`, `AGENTS.md` and `.cursor/rules/*.mdc`. Repositories can differ, by a profile of the process or by
an overlay that adds rules. For Claude Code it can also bring the hooks and skills of your tools, from packages that their
publishers sign.

- [Getting started](docs/getting-started.md): from nothing to compiled files, in ten minutes, or
  [with a process that you already have](docs/getting-started.md#7-bring-the-process-into-an-existing-repository)
- [Writing an adapter](docs/writing-an-adapter.md): teach it a tool, also for vendors
- Reference: [process source](docs/reference/process-source.md), [vocabulary](docs/reference/vocabulary.md),
  [overlays](docs/reference/overlays.md), [bindings](docs/reference/bindings.md), [adapters](docs/reference/adapters.md), [commands](docs/reference/commands.md),
  [manifest and lock](docs/reference/manifest.md)
- [Checking a release](docs/releasing.md#checking-a-release): verify the signature, or repeat the build

## What is planned

Later phases add workspaces with several repositories, and automation after a merge.

Bahamas ships no process of its own, and it is not a tracker, a knowledge store or a chat client.

The full design, including open risks, is in
[`docs/plan/01-PROCESS-STUDIO.md`](docs/plan/01-PROCESS-STUDIO.md).

## Feedback

Questions and use cases are welcome in [GitHub Issues](https://github.com/tweggen/nassau-studio/issues).
Please open an issue before writing code: the contribution terms are not written yet.

## Licence

[Apache License 2.0](LICENSE)
