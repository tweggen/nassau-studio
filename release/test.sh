#!/usr/bin/env bash
# Shows that compare.sh accepts equal builds and nothing else. DIR is a directory from build.sh.
#
#   release/test.sh DIR
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
built=$(cd "${1:?write it as: release/test.sh DIR}" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

fresh() { rm -rf "$work/copy"; cp -r "$built" "$work/copy"; binary=$(find "$work/copy" -name '*_linux_amd64'); }
sums() { (cd "$work/copy" && sha256sum --text bahamas_* > SHA256SUMS); }
rejects() {
  if "$here/compare.sh" "$built" "$work/copy" > "$work/log" 2>&1; then
    echo "compare.sh accepted: $1" >&2
    exit 1
  fi
  echo "rejected, as it should be: $1"
}

fresh
"$here/compare.sh" "$built" "$work/copy" > /dev/null
echo "accepted, as it should be: the same build twice"
fresh; echo x >> "$binary"; rejects "a changed binary with the old checksum"
fresh; echo x >> "$binary"; sums; rejects "a changed binary with its own checksum"
fresh; rm "$binary"; rejects "a missing binary"
fresh; rm "$binary"; sums; rejects "a missing binary that has no checksum either"
fresh; cp "$binary" "$work/copy/extra"; rejects "an additional file"
fresh; rm "$work/copy/SHA256SUMS"; rejects "no checksums"
