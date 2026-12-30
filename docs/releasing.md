# Releasing

The owner releases by pushing a tag. Nobody else does, and no agent.

```bash
git fetch origin
git tag -a v0.1.0 -m "v0.1.0" origin/main
git push origin v0.1.0
```

The workflow [`release.yml`](../.github/workflows/release.yml) then

1. checks that the tag is a version `v0.x.y` on `main`, and runs the tests;
2. builds six binaries, for Linux, macOS and Windows on amd64 and arm64, on two machines with different
   processors;
3. compares the two builds and runs the Linux binary in an empty container;
4. publishes a GitHub pre-release with the binaries and `SHA256SUMS`, only if all of that succeeded.

- **Give a commit only one release tag.** Go takes the highest one as the version, so the build of a lower one stops.
- **Never publish a version again with other content.** If something is wrong, fix it and release the next version.
  GitHub enforces this only if *Immutable releases* is on in the settings of the repository.
- If publishing failed for a reason outside the code, start the failed job again.
- **The tests do not run on macOS at the moment** (STU-40), neither in CI nor in this workflow. The notes of each
  release say so. If you have run `CGO_ENABLED=0 go test ./...` on a Mac at that commit, change that sentence afterwards.
- **Getting started names the version to install** (`docs/getting-started.md`). Change it in the last pull request before
  the tag, and push the tag soon after the merge, because until then its download does not exist.

Releases are pre-releases until they are signed. The version is in the binary through the tag; there is no number in
the source to change.

## Before a release: does Claude Code still run the hooks?

```bash
release/claude-code.sh
```

Run this by hand before each release, and after a new version of Claude Code that changes hooks or settings. It wires the example
package into a throwaway project and shows that a session runs its hook in a fresh clone and in a worktree. It needs a
`claude` that is signed in and makes two short requests to a cheap model, so it is not in CI.

## Who can create the tags

A tag ruleset protects them. In the settings of the repository, under *Rules*, *Rulesets*, *New tag ruleset*:

| Setting | Value |
|---|---|
| Name | `release tags` |
| Enforcement status | Active |
| Bypass list | *Repository admin*, always allowed |
| Target tags | include by pattern `v*` |
| Rules | *Restrict creations*, *Restrict updates*, *Restrict deletions* |

It stops other accounts and workflows. It does not stop a program that acts with the owner's own token, such as an agent
session on the owner's machine: for GitHub that is the owner.

## Trying the workflow

- A pull request that changes `release/`, the workflow or `go.mod` runs everything except publishing.
- `gh workflow run release.yml --ref v0.1.0 -f mismatch=true` changes the second build on purpose. It needs a tag that is
  already released. The job `verify` has to fail, and `publish` has to be shown as skipped, not as failed: a job that
  ran would fail too, because the release exists.

## Checking a binary

Anyone can repeat the build. The same tag gives the same bytes, whatever machine builds it and whatever
settings Go has there. It needs Go 1.21 or later, which downloads the exact version from `go.mod`, and `sha256sum`.

```bash
git clone https://github.com/tweggen/nassau-studio.git
cd nassau-studio
git checkout v0.1.0
release/build.sh ../build v0.1.0
```

This prints the checksums, which have to be the ones in the `SHA256SUMS` of the release.

The script in `v0.1.0` itself still follows settings made with `go env -w`. For that version, start it as
`GOENV=off GOFIPS140=off release/build.sh ../build v0.1.0`.
