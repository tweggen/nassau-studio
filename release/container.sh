#!/usr/bin/env bash
# Runs a Linux binary in a container that has nothing else in it: no shell, no libraries, no network.
#
#   release/container.sh BINARY
set -euo pipefail
binary=$(realpath "${1:?write it as: release/container.sh BINARY}")
cd "$(dirname "$0")/.."

root=$(mktemp -d)
image=bahamas-empty-$$
trap 'rm -rf "$root"; docker image rm --force "$image" > /dev/null 2>&1 || true' EXIT
install -m 755 "$binary" "$root/bahamas" # an artifact loses its mode on the way
cp -r examples "$root/examples"
tar --create --directory "$root" . | docker import - "$image" > /dev/null

run() { docker run --rm --network none --read-only "$image" /bahamas "$@"; }
run version
for binding in bare files; do
  run check --process examples/process --binding "examples/bindings/$binding.toml" \
    --out "examples/output/$binding" --outputs-only \
    --target agents-md --target claude-md --target cursor-rules --tags website,translations
done
