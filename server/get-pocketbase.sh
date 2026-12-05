#!/bin/sh
# Downloads the pinned PocketBase release next to this script and verifies its checksum.
set -eu
V=0.40.6
cd "$(dirname "$0")"
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) P=linux_amd64 ;;
  Linux-aarch64) P=linux_arm64 ;;
  Darwin-arm64) P=darwin_arm64 ;;
  Darwin-x86_64) P=darwin_amd64 ;;
  *) echo "Unsupported platform: $(uname -sm)" >&2; exit 1 ;;
esac
Z=pocketbase_${V}_${P}.zip
U=https://github.com/pocketbase/pocketbase/releases/download/v$V
curl -fsSLO "$U/$Z"
if command -v sha256sum >/dev/null; then SUM="sha256sum"; else SUM="shasum -a 256"; fi
curl -fsSL "$U/checksums.txt" | grep " $Z\$" | $SUM -c -
unzip -o -q "$Z" pocketbase && rm "$Z"
./pocketbase --version
