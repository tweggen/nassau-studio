# CLAUDE.md

Guidance for agents working in this repository.

## What this is

Bahamas compiles an organisation's engineering process, written once in
tool-neutral terms, into the instruction files that coding agents read in each repository:
`CLAUDE.md`, `AGENTS.md` and Cursor rules. The design is
[`docs/plan/01-PROCESS-STUDIO.md`](docs/plan/01-PROCESS-STUDIO.md). Its §10 is decided; do not
reopen it.

**Status: P1, the compiler, is complete. P2a, manifest and lock, is being built** in the steps of
[`docs/plan/03-P2A-MANIFEST.md`](docs/plan/03-P2A-MANIFEST.md) §10, one ticket and one PR each. A later
phase needs its own plan, approved by the owner, before any code.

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

```bash
go build -trimpath .        # writes ./bahamas
go test ./...
gofmt -l .                  # must print nothing
go vet ./...
go mod tidy -diff           # must print nothing
```

- Set `CGO_ENABLED=0`, as CI does. An older `go` command downloads the version in the `toolchain` line
  of `go.mod`, a newer one is used as it is; CI requires exactly that version.
- `main.go` only calls `internal/cli`. All other packages are under `internal/`: the command line and
  the file formats are the public interface, not a Go API.
- The formats are described in `docs/reference/`. A change to what the compiler accepts or produces
  changes that page and a test in the same PR.
- Commands exit with 0 for success and 2 for an error. 1 means the command worked and found
  something to report, such as a difference (plan 02 §1).
- The version comes from the git tag through Go's build information. Never write one in the source.
- Only the owner pushes release tags; [`docs/releasing.md`](docs/releasing.md) describes a release.
- CI runs the same commands on Linux and Windows. The job `ci` succeeds only if all of them do. macOS is
  suspended (STU-40): the code is only compiled and vetted for it, on Linux, and its tests do not run.
- A new dependency needs a reason in its PR (plan 02 §7).
