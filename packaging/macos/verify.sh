#!/bin/bash
# Smoke-test a locally built preview. Ad hoc signatures show integrity only.
set -euo pipefail
[[ $(uname -sm) == 'Darwin arm64' && $# == 1 && -f "$1" ]] || {
  echo 'Usage on Apple Silicon: verify.sh PATH_TO_LOCAL_PREVIEW.dmg' >&2
  exit 2
}
image=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
cd "$(dirname "$0")/../.."
source packaging/macos/signing.sh
configure_signing "$(plutil -extract CFBundleIdentifier raw packaging/macos/Info.plist)"
hdiutil verify "$image"
mount=$(mktemp -d)
attached=false
cleanup() {
  if "$attached"; then hdiutil detach -quiet "$mount"; fi
  if [[ -d "$mount" ]]; then rmdir "$mount"; fi
}
trap cleanup EXIT
hdiutil attach -readonly -nobrowse -noautoopen -mountpoint "$mount" "$image"
attached=true
app="$mount/WinRei.app"
resources="$app/Contents/Resources"
[[ $(readlink "$mount/Applications") == /Applications ]]
plutil -lint "$app/Contents/Info.plist" "$resources/ko.lproj/InfoPlist.strings"
verify_component "$app" "$app_id"
verify_component "$resources/winrei" "$app_id.cli"
for file in "$app/Contents/MacOS/WinRei" "$resources/winrei"; do
  lipo -verify_arch arm64 "$file"
done
cmp skills/winrei/SKILL.md "$resources/skill/SKILL.md"
[[ -s "$resources/Notices.txt" && -s "$resources/WinRei.icns" ]]
WINREI_TEST_RESOURCES="$resources" go test -mod=readonly -count=1 -v ./internal/setup
shasum -a 256 "$image"
if [[ $signer == - ]]; then
  echo 'Local preview checks passed with ad hoc signatures.'
else
  echo 'Local preview checks passed with matching Developer ID app and CLI signatures.'
fi
echo 'No DMG signing or notarization check.'
