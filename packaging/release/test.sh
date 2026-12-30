#!/bin/bash
set -euo pipefail
go test -count=1 ./packaging/release
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GITHUB_SHA=0123456789abcdef0123456789abcdef01234567 WINREI_VERSION=v0.1.0-alpha.1
mkdir "$tmp/mac" "$tmp/windows"
echo dmg > "$tmp/mac/WinRei.dmg"
echo exe > "$tmp/windows/WinRei-Setup.exe"
for dir in mac windows; do head -n 1 packaging/licenses/fixbuf.txt > "$tmp/$dir/NOTICES.txt"; done
cp packaging/windows/guide.txt "$tmp/windows/README.txt"
(
  cd "$tmp/windows"
  printf '\tbuild\tvcs.revision=%s\r\n\tbuild\tvcs.modified=false\r\nAuthenticode=NotSigned\r\n' "$GITHUB_SHA" > BUILD.txt
  shasum -a 256 BUILD.txt NOTICES.txt README.txt WinRei-Setup.exe | awk '{printf "%s  %s\r\n", toupper($1), $2}' > SHA256SUMS
)
assets=packaging/release/assets.sh
"$assets" assemble "$tmp" "$tmp/out"
"$assets" check "$tmp/out"
test "$(grep -c "^WinRei Host · Windows 11 x64 · $WINREI_VERSION\$" "$tmp/out/NOTICES.txt")" = 5
reject() {
  if "$@" >/dev/null 2>&1; then echo "Expected rejection of $*" >&2; exit 1; fi
}
reject env WINREI_VERSION=v0.1.0-alpha.2 "$assets" check "$tmp/out"
reject env GITHUB_SHA=1123456789abcdef0123456789abcdef01234567 "$assets" assemble "$tmp" "$tmp/mismatch"
echo changed >> "$tmp/out/WinRei.dmg"
reject "$assets" check "$tmp/out"
rm "$tmp/out/WinRei-Setup.exe"
reject "$assets" check "$tmp/out"
echo changed >> "$tmp/windows/WinRei-Setup.exe"
reject "$assets" assemble "$tmp" "$tmp/tampered"
sed -i.bak '$d' "$tmp/windows/SHA256SUMS"
reject "$assets" assemble "$tmp" "$tmp/missing-digest"
