#!/bin/bash
# assemble INPUT NEW_DIR | check DIR. Run with the checked-out version and commit.
set -euo pipefail
: "${WINREI_VERSION:?}" "${GITHUB_SHA:?}"
[[ $GITHUB_SHA =~ ^[a-f0-9]{40}$ ]] || exit 1
source_line="WinRei $WINREI_VERSION from $GITHUB_SHA"
files=(WinRei.dmg WinRei-Setup.exe NOTICES.txt)
case $1 in
  assemble)
    mac="$2/mac"
    win="$2/windows"
    out=$3
    mkdir "$out"
    # PowerShell writes uppercase hashes and CRLF. Never follow paths from the manifest.
    (cd "$win" && shasum -a 256 BUILD.txt NOTICES.txt README.txt WinRei-Setup.exe |
      diff -iu <(tr -d '\r' < SHA256SUMS) -)
    build=$(tr -d '\r' < "$win/BUILD.txt" | cut -f3-)
    grep -Fxq "vcs.revision=$GITHUB_SHA" <<< "$build"
    grep -Fxq 'vcs.modified=false' <<< "$build"
    grep -Fxq 'Authenticode=NotSigned' <<< "$build"
    for path in "$win" "$mac"; do
      grep -Fq 'WinRei includes go.dedis.ch/fixbuf' "$path/NOTICES.txt"
    done
    cp "$mac/WinRei.dmg" "$win/WinRei-Setup.exe" "$out/"
    {
      echo "$source_line"
      echo 'Windows setup (unsigned)'
      sed -E "s/^(WinRei Host · Windows 11 x64 · ).*/\\1$WINREI_VERSION/" "$win/README.txt"
      echo
      cat "$win/BUILD.txt" "$win/NOTICES.txt"
      echo 'Mac app and CLI'
      cat "$mac/NOTICES.txt"
    } > "$out/NOTICES.txt"
    ;;
  check) out=$2 ;;
  *) exit 2 ;;
esac
cd "$out"
for file in "${files[@]}"; do [[ -s $file && ! -L $file ]] || exit 1; done
[[ $(head -n 1 NOTICES.txt) == "$source_line" ]] || exit 1
if [[ $1 == assemble ]]; then
  shasum -a 256 "${files[@]}" > SHA256SUMS
else
  shasum -a 256 "${files[@]}" | diff -u SHA256SUMS -
fi
