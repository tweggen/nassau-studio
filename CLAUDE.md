# CLAUDE.md

Guidance for agents working in this repository.

## What this is

Bahamas compiles an organisation's engineering process, written once in
tool-neutral terms, into the instruction files that coding agents read in each repository:
`CLAUDE.md`, `AGENTS.md` and Cursor rules. The design is
[`docs/plan/01-PROCESS-STUDIO.md`](docs/plan/01-PROCESS-STUDIO.md). Its §10 is decided; do not
reopen it.

**Status: design only.** There is no code yet. No Go is written before the owner has approved the
P1 plan.

## What belongs here

This repository is **public** and generic. Keep out of it, including commits, PRs and issues:

- one organisation's process rules, profiles or bindings (Nassau's are in the private
  `tweggen/nassau-process`);
- secrets, customer or prospect names, and internal hostnames.

Bahamas's own code and documentation name a specific tool only inside an adapter.

## How work is done

Maintainers follow Nassau's process, `NASSAU-PROCESS.md`. Until Bahamas compiles it for this
repository, read it from the maintainer's checkout at `../cyber/NASSAU-PROCESS.md`. If that file is
missing, these rules are enough:

- Every change has a ticket and its own branch, in a worktree beside the checkout, and arrives as a
  PR. Never push to `main` and never merge; the owner merges.
- A ticket moves to Done only once its PR is confirmed merged.
- A large, security-relevant or format-changing piece of work gets a plan in `docs/plan/`, approved
  by the owner before implementation.

For this repository:

- **Tracker:** YouTrack project `STU` is the work queue. GitHub Issues takes outside reports; an
  accepted issue gets an STU ticket that links to it.
- **Names:** the product is Bahamas and the command is `bahamas`. "Process Studio" was its working
  name; the repository, the tracker key and the design's file name keep it. Never abbreviate the
  repository name to its initials, in prefixes and package names either: they read badly in German.
- **Knowledge:** the thinktank notebook `Studio`. Ask it for the reason behind something before
  searching the code, and record decisions there when they are made.
- **Plans:** `docs/plan/NN-NAME.md`. A plan's status is a line in its header; the file does not move
  when the status changes.
- **Cyber is out of bounds.** Never change `../cyber` from here. Tell the owner what it needs.

## Build and test

Nothing to build yet. The P1 plan decides the layout and the commands, and the PR that adds the
first Go code replaces this section with them.
