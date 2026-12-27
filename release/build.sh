#!/usr/bin/env bash
# Builds the binaries of a release into an empty directory, with their checksums.
#
#   release/build.sh DIR [TAG]
#
# The result depends only on the commit and its tag, so anyone can repeat it and compare. With TAG,
# the checkout has to be exactly that version. Without it, the version comes from the last commit.
set -euo pipefail
cd "$(dirname "$0")/.."

out=${1:?write it as: release/build.sh DIR [TAG]}
tag=${2:-}
mkdir -p "$out"
if [ -n "$(ls -A "$out")" ]; then
  echo "$out is not empty" >&2
  exit 2
fi
out=$(cd "$out" && pwd)

# Everything outside the source that could change a binary.
GOTOOLCHAIN=$(awk '$1 == "toolchain" { print $2 }' go.mod)
export GOTOOLCHAIN CGO_ENABLED=0 GOAMD64=v1 GOARM64=v8.0 GOFLAGS= GOEXPERIMENT= GOWORK=off

for platform in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  export GOOS=${platform%/*} GOARCH=${platform#*/}
  suffix=
  if [ "$GOOS" = windows ]; then suffix=.exe; fi
  go build -trimpath -buildvcs=true -o "$out/new" .

  version=$(go version -m "$out/new" | awk '$1 == "mod" { print $3 }')
  case $version in
    *+dirty | "" | "(devel)")
      echo "the version is \"$version\": the checkout has changes or no git history" >&2
      exit 1 ;;
  esac
  if [ -n "$tag" ] && [ "$version" != "$tag" ]; then
    echo "the version is $version and not $tag" >&2
    exit 1
  fi
  mv "$out/new" "$out/bahamas_${version}_${GOOS}_${GOARCH}${suffix}"
done

cd "$out"
sha256sum --text bahamas_* > SHA256SUMS
cat SHA256SUMS
