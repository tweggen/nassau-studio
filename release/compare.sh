#!/usr/bin/env bash
# Succeeds only if two directories written by build.sh have the same six binaries.
#
#   release/compare.sh DIR DIR
#
# It computes the checksums itself and does not rely on the two files SHA256SUMS alone.
set -euo pipefail

one=${1:?write it as: release/compare.sh DIR DIR}
two=${2:?write it as: release/compare.sh DIR DIR}

for dir in "$one" "$two"; do
  count=$(find "$dir" -mindepth 1 | wc -l)
  if [ "$count" -ne 7 ] || [ "$(wc -l < "$dir/SHA256SUMS")" -ne 6 ]; then
    echo "$dir does not have exactly six binaries and SHA256SUMS" >&2
    exit 1
  fi
  (cd "$dir" && sha256sum --check --strict SHA256SUMS)
done
if ! diff "$one/SHA256SUMS" "$two/SHA256SUMS"; then
  echo "the two builds differ" >&2
  exit 1
fi
echo "The two builds are the same."
