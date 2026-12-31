# Releasing

The owner releases: by pushing a tag, signing what the workflow has built, and publishing it. Nobody else does any of
these three, and no agent. An agent also never uses the private key or looks for it.

## Before a release: does Claude Code still run the hooks?

```bash
release/claude-code.sh
```

Run this by hand before each release, and after a new version of Claude Code that changes hooks or settings. It wires
the example package into a throwaway project and shows that a session runs its hook in a fresh clone and in a worktree.
It needs a `claude` that is signed in and makes two short requests to a cheap model, so it is not in CI.

## 1. Push the tag

```bash
git fetch origin
git tag -a v0.5.0 -m "v0.5.0" origin/main
git push origin v0.5.0
```

The workflow [`release.yml`](../.github/workflows/release.yml) then

1. checks that the tag is a version `v0.x.y` on `main`, and runs the tests;
2. builds six binaries, for Linux, macOS and Windows on amd64 and arm64, on two machines with different
   processors;
3. compares the two builds and runs the Linux binary in an empty container;
4. makes a draft of the release with the binaries and `SHA256SUMS`, only if all of that succeeded. Only people who can
   write to the repository see a draft.

- **Give a commit only one release tag.** Go takes the highest one as the version, so the build of a lower one stops.
- **Two guides name the version:** [Getting started](getting-started.md) and [Checking a release](#checking-a-release).
  The notes of a release link to the second one as it is at the tag. Change both in the last pull request before the tag.
  Tag, sign and publish soon after the merge, because until then the download does not exist.
- **If making the draft failed** for a reason outside the code, start the failed job again. It stops if there is already
  a draft or a release for the tag. A draft can be incomplete, because the upload broke off. Look at it with
  `gh release view v0.5.0`. If one of the seven files is missing, delete the draft with `gh release delete v0.5.0`,
  without `--cleanup-tag`, and start the job again.
- **The tests do not run on macOS at the moment** (STU-40), neither in CI nor in this workflow. The notes of each
  release say so. If you have run `CGO_ENABLED=0 go test ./...` on a Mac at that commit, change that sentence afterwards.

## 2. Sign and publish

You need Linux, `gh` signed in, OpenSSH 8.1 or newer and Go 1.21 or newer. Copy one block at a time into the same
terminal, and go on only if it succeeded.

**Get the tag into a new directory.** The last line has to show the commit that you have tagged.

```bash
VERSION=v0.5.0
cd "$(mktemp -d)" &&
  git clone --quiet https://github.com/tweggen/nassau-studio.git &&
  cd nassau-studio &&
  git checkout --quiet "$VERSION" &&
  git log -1 --oneline --decorate
```

**Build it yourself.**

```bash
release/build.sh ../build "$VERSION"
```

**Wait for the workflow,** which makes the draft a few minutes after the tag. This command ends when it has finished:

```bash
gh run watch --exit-status "$(gh run list --workflow release.yml --branch "$VERSION" --limit 1 --json databaseId --jq '.[0].databaseId')"
```

**Compare with the draft.** The last line has to be `The two builds are the same.` If it says `release not found`, there is no
draft yet.

```bash
gh release download "$VERSION" --dir ../draft &&
  release/compare.sh ../draft ../build
```

**Sign the checksums of your own build.** `ssh-keygen` asks for the passphrase. It would ask a running `ssh-agent`
first, also with `-f`; without `SSH_AUTH_SOCK` it cannot. Write the path into the first line before you copy it.

```bash
KEY=<path of the private key>
env -u SSH_AUTH_SOCK ssh-keygen -Y sign -n bahamas-release -f "$KEY" ../build/SHA256SUMS
```

**Verify the signature** for the checksums in the draft, with the public key in the tag.

```bash
ssh-keygen -Y verify -f release/signers -I bahamas -n bahamas-release \
  -s ../build/SHA256SUMS.sig < ../draft/SHA256SUMS
```

It has to print this:

```text
Good "bahamas-release" signature for bahamas with ED25519 key SHA256:KOlXsyAwY2iomNYhtcHr2pMf3b0HWg0ZOHDUpWYBdnk
```

**Add the signature to the draft** and look at it: it has eight files now, and the notes are right.

```bash
gh release upload "$VERSION" ../build/SHA256SUMS.sig &&
  gh release view "$VERSION"
```

**Publish.** This downloads the draft once more and checks it as it is now. It publishes only if there are exactly eight
files, the binaries fit the checksums, the signature fits too, and the checksums are those of your own build.

```bash
rm -rf ../last &&
  gh release download "$VERSION" --dir ../last &&
  [ "$(ls -A ../last | wc -l)" -eq 8 ] &&
  (cd ../last && sha256sum --check --strict SHA256SUMS) &&
  ssh-keygen -Y verify -f release/signers -I bahamas -n bahamas-release \
    -s ../last/SHA256SUMS.sig < ../last/SHA256SUMS &&
  cmp ../last/SHA256SUMS ../build/SHA256SUMS &&
  gh release edit "$VERSION" --draft=false --latest
```

The last line it prints has to be the address of the release. After anything else, the draft is not published. If it
prints nothing at all, the number of files is wrong.

**Then check the release as a stranger would,** with the commands in [Checking a release](#checking-a-release). They use
the public download and not your login. So they show that everybody gets the right files, and they find a file that was
exchanged after the last check. Delete the new directories when you are done.

- **If you start again,** do it from the first block, which makes a new directory. If `SHA256SUMS.sig` is already in the draft,
  remove it after that block with `gh release delete-asset "$VERSION" SHA256SUMS.sig`. Otherwise `compare.sh` refuses the
  eighth file.
- **If the builds differ, do not sign.** Delete neither the draft nor the tag before you know the reason: they are the
  evidence. Then fix it and release the next version.
- **Never publish a version again with other content.** If something is wrong, fix it and release the next version.
  GitHub enforces this only if *Immutable releases* is on in the settings of the repository. A draft can be changed in
  any case, so the signature has to be there before you publish.

## The key

- **The private key** is only for signatures. It has a passphrase and is never loaded into `ssh-agent`. It is in a
  directory of its own that only the owner can read, outside of every repository and outside of `~/.ssh`, because some
  desktops load the keys there by themselves. The passphrase is not in the keyring of the desktop. A copy of the key is
  kept offline, apart from its passphrase.
- **The public key** is in [`release/signers`](../release/signers), in the form that `ssh-keygen` reads, in the notes
  that `release.yml` writes, and in [Getting started](getting-started.md). Its fingerprint is above. A test fails if
  they differ.
- **If the key is lost,** make a new one and change all these places in one pull request, before the next tag. Say in the
  notes of the next release that the key is a new one, and why. Releases that are already published keep their signature,
  and the `release/signers` of their own tag fits it.
- **If somebody else may have it,** do the same at once. The old signatures then prove nothing any more, so say that in
  the notes of the releases that have one. Whoever wants to be sure repeats the build.
- **If the key also signs [packages](reference/adapters.md#the-signature),** these need a signature by the new one, and
  each repository that uses them has to name the new one in its [manifest](reference/manifest.md#packages).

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
session on the owner's machine: for GitHub that is the owner. It also protects only the tags and not the files of a
release. The signature is for both cases, because it needs the passphrase.

## Trying the workflow

- A pull request that changes `release/`, the workflow or `go.mod` runs everything except the job `draft`.
- `gh workflow run release.yml --ref v0.5.0 -f mismatch=true` changes the second build on purpose. It needs a tag that
  is already released, and runs the workflow as it was at that tag. The job `verify` has to fail, and `draft` has to be
  shown as skipped, not as failed: a job that ran would fail too, because the release exists. Up to `v0.3.0` that job is
  called `publish`.

## Checking a release

Anyone can do this. It needs `git`, `curl`, OpenSSH 8.1 or newer and `sha256sum`, or `shasum -a 256` instead.

`v0.1.0` to `v0.3.0` are pre-releases without a signature, and stay unsigned. For them you can only
[repeat the build](#repeating-the-build).

```bash
VERSION=v0.5.0
URL="https://github.com/tweggen/nassau-studio/releases/download/$VERSION"
cd "$(mktemp -d)" &&
  git clone --quiet https://github.com/tweggen/nassau-studio.git &&
  git -C nassau-studio checkout --quiet "$VERSION" &&
  mkdir public && cd public
```

**The signature, and then the binaries:**

```bash
curl -fsSL --remote-name-all "$URL/SHA256SUMS" "$URL/SHA256SUMS.sig" &&
  ssh-keygen -Y verify -f ../nassau-studio/release/signers -I bahamas -n bahamas-release \
    -s SHA256SUMS.sig < SHA256SUMS &&
  for name in $(awk '{ print $2 }' SHA256SUMS); do curl -fsSLO "$URL/$name"; done &&
  sha256sum --check --strict SHA256SUMS
```

This has to print `Good "bahamas-release" signature for bahamas` with the fingerprint
`SHA256:KOlXsyAwY2iomNYhtcHr2pMf3b0HWg0ZOHDUpWYBdnk`, and then `OK` for each of the six binaries. If the signature does not
fit, it stops before the binaries.

The signature shows that the owner's key was used for these files. The key comes from the same place as the files, so
whoever can change both can deceive you the first time. So keep a copy of `release/signers` from your first check outside
of the clone. For each later version, compare it after the first block above, before you verify the signature. Write the
path of your copy into the first line:

```bash
SIGNERS=<path of your copy>
cmp "${SIGNERS:?}" ../nassau-studio/release/signers && echo "The same key."
```

If the key is another one, the notes of the release have to say why.

### Repeating the build

The same tag gives the same bytes, whatever machine builds it and whatever settings Go has there. So you do not have to
believe the signature or the workflow. It needs Go 1.21 or later, which downloads the exact version from `go.mod`. After
the commands above:

```bash
../nassau-studio/release/build.sh ../build "$VERSION" &&
  diff SHA256SUMS ../build/SHA256SUMS && echo "The same build."
```

Without them, a clone of the tag is enough: `release/build.sh` prints the checksums, which have to be the ones in the
`SHA256SUMS` of the release.

The script in `v0.1.0` itself still follows settings made with `go env -w`. For that version, start it as
`GOENV=off GOFIPS140=off release/build.sh ../build v0.1.0`.
