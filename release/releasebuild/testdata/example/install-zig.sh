#!/bin/sh
# Installs the Zig release below into the directory given as the only argument and refuses any download
# whose SHA-256 differs from the one fixed here. The sums are those of ziglang.org/download/index.json.
set -eu
version=0.17.1
[ $# -eq 1 ] || { echo "usage: install-zig.sh <directory>" >&2; exit 2; }
case "$(uname -s)-$(uname -m)" in
Linux-x86_64) host=x86_64-linux sum=3581863e3cbcfd0fce0efc682ce7e9e93da96668a977791d356a26d2a7e9b17a ;;
Darwin-arm64) host=aarch64-macos sum=75f1bc7a1e9852f17ec9a0c1895f767c4ec56d46bc8a834920eece1d0359dd8d ;;
*) echo "no Zig archive with a known checksum for $(uname -s) $(uname -m)" >&2; exit 1 ;;
esac
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL --retry 3 -o "$tmp/zig.tar.xz" "https://ziglang.org/download/$version/zig-$host-$version.tar.xz"
if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/zig.tar.xz"); else got=$(shasum -a 256 "$tmp/zig.tar.xz"); fi
[ "${got%% *}" = "$sum" ] || { echo "the Zig download does not match the expected SHA-256" >&2; exit 1; }
tar -xJf "$tmp/zig.tar.xz" -C "$1" --strip-components=1
# Zig brings no macOS system libraries such as libresolv; the darwin targets link against the SDK of the
# machine through this link.
if [ "$host" = aarch64-macos ]; then
  sdk=$(xcrun --show-sdk-path)
  ln -s "$sdk" "$1/sdk"
fi
