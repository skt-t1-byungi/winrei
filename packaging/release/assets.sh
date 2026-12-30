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
    grep -Fq "vcs.revision=$GITHUB_SHA" "$win/BUILD.txt"
    grep -Fq 'vcs.modified=false' "$win/BUILD.txt"
    grep -Fxq 'Authenticode=NotSigned' <(tr -d '\r' < "$win/BUILD.txt")
    (cd "$win" && tr -d '\r' < SHA256SUMS | shasum -a 256 -c -)
    for path in "$win" "$mac"; do
      grep -Fq 'WinRei includes go.dedis.ch/fixbuf' "$path/NOTICES.txt"
    done
    cp "$mac/WinRei.dmg" "$win/WinRei-Setup.exe" "$out/"
    {
      echo "$source_line"
      echo 'Windows setup (unsigned)'
      sed -e "s/Private preview/$WINREI_VERSION/g" -e "s/비공개 미리보기/$WINREI_VERSION/g" "$win/README.txt"
      echo
      cat "$win/BUILD.txt" "$win/NOTICES.txt"
      echo 'Mac app and CLI'
      cat "$mac/NOTICES.txt"
    } > "$out/NOTICES.txt"
    (cd "$out" && shasum -a 256 "${files[@]}" > SHA256SUMS)
    ;;
  check) out=$2 ;;
  *) exit 2 ;;
esac
cd "$out"
for file in "${files[@]}"; do [[ -s $file && ! -L $file ]] || exit 1; done
[[ $(head -n 1 NOTICES.txt) == "$source_line" ]] || exit 1
# Recompute the exact list. Never interpret arbitrary paths from a downloaded file.
shasum -a 256 "${files[@]}" | diff -u SHA256SUMS -
shasum -a 256 SHA256SUMS
