# CLAUDE.md

Guidance for agents working in this repository.

## What this is

Bahamas compiles an organisation's engineering process, written once in
tool-neutral terms, into the instruction files that coding agents read in each repository:
`CLAUDE.md`, `AGENTS.md` and Cursor rules. The design is
[`docs/plan/01-PROCESS-STUDIO.md`](docs/plan/01-PROCESS-STUDIO.md). Its §10 is decided; do not
reopen it.

**Status: P1, the compiler, and P2a, manifest and lock, are complete** (design §7). P2c, wiring, has an approved plan,
[`docs/plan/05-P2C-WIRING.md`](docs/plan/05-P2C-WIRING.md), and is in progress, and so has P2b,
init and overlays, [`docs/plan/06-P2B-INIT-AND-OVERLAYS.md`](docs/plan/06-P2B-INIT-AND-OVERLAYS.md). No other phase has one yet. Each needs its
own plan, approved by the owner, before any code.

## What belongs here

This repository is **public** and generic. Keep out of it, including commits, PRs and issues:

- one organisation's process rules, profiles or bindings (Nassau's are in the private
  `tweggen/nassau-process`). The one exception is the compiled process that this repository itself works by;
- secrets, customer or prospect names, and internal hostnames.

Bahamas's own code and documentation name a specific tool only inside an adapter.

## How work is done

@NASSAU-PROCESS.md

That file is compiled by Bahamas itself from a private source, `tweggen/nassau-process`. Never edit it, nor the marked part
of `AGENTS.md`; CI finds that. A maintainer changes the source and runs `bahamas upgrade`.

For this repository:

- **Tracker:** GitHub Issues takes outside reports. Open an issue before you write code: the contribution terms are not
  written yet. Without write access you cannot assign an issue or set a label: say in a comment that you take it and in
  which branch, and a maintainer does the rest. Maintainers work from another tracker, see below.
- **Names:** the product is Bahamas and the command is `bahamas`. "Process Studio" was its working
  name; the repository, the tracker key and the design's file name keep it. Never abbreviate the
  repository name to its initials, in prefixes and package names either: they read badly in German.
- **Plans:** `docs/plan/NN-NAME.md`. A plan's status is a line in its header; the file does not move
  when the status changes. A change to a format in `docs/reference/` needs an approved plan whatever its size, because
  the formats are what others build on.

### Maintainers

You are a maintainer's agent if your instructions also contain `.bahamas-local/NASSAU-PROCESS.md`. This section and that
file are only for you.

- **`.bahamas-local/NASSAU-PROCESS.md` replaces `NASSAU-PROCESS.md`.** It is the same process with the maintainers' own
  tools. Where the two differ, follow only the local one.
- **Tracker:** YouTrack project `STU` is the work queue. An accepted GitHub issue gets an STU ticket that links to it.
- **Knowledge:** the thinktank notebook `Studio`. Ask it for the reason behind something before searching the code, and
  record decisions there when they are made. What outside contributors have to know also goes to `docs/DECISIONS.md`.
- **Cyber is out of bounds.** Never change `../cyber` from here. Tell the owner what it needs.

To write the local file, or to bring it up to date, in the main checkout with `../nassau-process` beside it:

```bash
mkdir -p .bahamas-local
bahamas sync --process ../nassau-process/process --binding ../nassau-process/bindings/house.toml \
  --target claude-md --param github.repo=tweggen/nassau-studio --outputs-only --out .bahamas-local
```

The same command with `check` in place of `sync` says whether the local file is current. `CLAUDE.local.md` needs the line
`@.bahamas-local/NASSAU-PROCESS.md`. Neither file is checked in, so start sessions in the main checkout and not in a
worktree.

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
- Only the owner pushes release tags, signs releases and publishes them; [`docs/releasing.md`](docs/releasing.md)
  describes a release. An agent never uses the private key or looks for it.
- CI runs the same commands on Linux and Windows. The job `ci` succeeds only if all of them do. macOS is
  suspended (STU-40): the code is only compiled and vetted for it, on Linux, and its tests do not run.
- A new dependency needs a reason in its PR (plan 02 §7).
