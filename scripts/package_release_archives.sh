#!/usr/bin/env bash
# Pack each raw release binary in dist/ into a compressed archive next to it.
# The raw binaries stay: older StashBooru versions find their update by the
# raw asset name. Archives keep the binary's name and executable bit.
set -euo pipefail

dist=${1:-dist}
cd "$dist"

for bin in stash-linux stash-linux-arm64v8 stash-linux-arm32v7 stash-linux-arm32v6 stash-freebsd stash-macos; do
  [[ -s "$bin" ]] || { echo "Missing binary: $bin" >&2; exit 1; }
  chmod +x "$bin"
  tar --owner=0 --group=0 --numeric-owner -cf - "$bin" | xz -9 -T0 > "$bin.tar.xz"
done

[[ -s stash-win.exe ]] || { echo "Missing binary: stash-win.exe" >&2; exit 1; }
rm -f stash-win.zip
zip -9 -q stash-win.zip stash-win.exe

ls -l ./*.tar.xz stash-win.zip
