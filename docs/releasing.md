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

A release cannot be repeated with other content: if something is wrong, fix it and release the next version. If
publishing failed for a reason outside the code, start the failed job again.

Releases are pre-releases until they are signed. The version is in the binary through the tag; there is no number in
the source to change.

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
- `gh workflow run release.yml --ref v0.1.0 -f mismatch=true` changes the second build on purpose. The job `verify` has to
  fail and `publish` has to be skipped.

## Checking a binary

Anyone can repeat the build. The same commit gives the same bytes, whatever machine builds it. It needs Go, which
downloads the exact version from `go.mod`, and `sha256sum`.

```bash
git clone https://github.com/tweggen/nassau-studio.git
cd nassau-studio
git checkout v0.1.0
release/build.sh ../build v0.1.0
```

This prints the checksums, which have to be the ones in the `SHA256SUMS` of the release.
