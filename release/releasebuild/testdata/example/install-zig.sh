#!/bin/sh
# Installs the Zig release below into the directory given as the only argument and refuses any download
# whose SHA-256 differs from the one fixed here. The sums are those of ziglang.org/download/index.json.
set -eu
version=0.17.1
# Mirrors from ziglang.org/download/community-mirrors.txt; ziglang.org itself promises no speed and comes last.
sources="https://pkg.hexops.org/zig https://pkg.alexrp.com/zig https://ziglang.freetls.fastly.net https://ziglang.org/download/$version"
[ $# -eq 1 ] || { echo "usage: install-zig.sh <directory>" >&2; exit 2; }
case "$(uname -s)-$(uname -m)" in
Linux-x86_64) host=x86_64-linux sum=3581863e3cbcfd0fce0efc682ce7e9e93da96668a977791d356a26d2a7e9b17a ;;
Darwin-arm64) host=aarch64-macos sum=75f1bc7a1e9852f17ec9a0c1895f767c4ec56d46bc8a834920eece1d0359dd8d ;;
*) echo "no Zig archive with a known checksum for $(uname -s) $(uname -m)" >&2; exit 1 ;;
esac
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sha256() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi; }
found=
for source in $sources; do
  # Leaves a source that does not connect in 10 s, stays below 500 kB/s for 15 s or needs more than 3 minutes.
  if ! curl -fsSL --connect-timeout 10 --speed-limit 500000 --speed-time 15 --max-time 180 \
    -o "$tmp/zig.tar.xz" "$source/zig-$host-$version.tar.xz?source=install-zig.sh"; then
    echo "no Zig download from $source" >&2
    continue
  fi
  got=$(sha256 "$tmp/zig.tar.xz")
  if [ "${got%% *}" = "$sum" ]; then found=1; break; fi
  echo "the Zig download from $source does not match the expected SHA-256" >&2
done
[ -n "$found" ] || { echo "no source delivered Zig $version" >&2; exit 1; }
tar -xJf "$tmp/zig.tar.xz" -C "$1" --strip-components=1
# Zig brings no macOS system libraries such as libresolv; the darwin targets link against the SDK of the
# machine through this link.
if [ "$host" = aarch64-macos ]; then
  sdk=$(xcrun --show-sdk-path)
  ln -s "$sdk" "$1/sdk"
fi
