#!/bin/bash
# Verify a mounted image and exercise setup in temporary homes.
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
if [[ -n ${WINREI_VERSION:-} && $signer != - ]]; then
  codesign --verify --strict -R="anchor apple generic and certificate leaf = H\"$signer\"" "$image"
  xcrun stapler validate "$image"
  spctl --assess --type open --context context:primary-signature "$image"
fi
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
[[ $(readlink "$mount/Applications") == /Applications ]] || exit 1
[[ -s "$mount/.DS_Store" && -s "$mount/.background.tiff" ]] || exit 1
cmp "$mount/.VolumeIcon.icns" "$resources/WinRei.icns"
[[ $(plutil -extract CFBundleIconFile raw "$app/Contents/Info.plist") == WinRei.icns ]] || exit 1
plutil -lint "$app/Contents/Info.plist" "$resources"/{ko,ja,zh-Hans,zh-Hant}.lproj/InfoPlist.strings
if [[ -n ${WINREI_VERSION:-} ]]; then
  [[ $(plutil -extract WinReiVersion raw "$app/Contents/Info.plist") == "$WINREI_VERSION" ]] || exit 1
  cmp "$resources/Notices.txt" "$(dirname "$image")/NOTICES.txt"
  if [[ $signer != - ]]; then spctl --assess --type execute "$app"; fi
fi
verify_component "$app" "$app_id"
verify_component "$resources/winrei" "$app_id.cli"
for file in "$app/Contents/MacOS/WinRei" "$resources/winrei"; do
  lipo "$file" -verify_arch arm64
  if [[ -n ${GITHUB_SHA:-} && -n ${WINREI_VERSION:-} ]]; then
    info=$(go version -m "$file")
    grep -F "vcs.revision=$GITHUB_SHA" <<< "$info"
    grep -F 'vcs.modified=false' <<< "$info"
  fi
done
cmp skills/winrei/SKILL.md "$resources/skill/SKILL.md"
[[ -s "$resources/Notices.txt" && -s "$resources/WinRei.icns" ]] || exit 1
WINREI_TEST_RESOURCES="$resources" go test -mod=readonly -count=1 -v ./internal/setup
shasum -a 256 "$image"
if [[ -n ${WINREI_VERSION:-} && $signer != - ]]; then
  echo 'Verified the Developer ID app, CLI, signed disk image and notarization ticket.'
  exit 0
elif [[ $signer == - ]]; then
  echo 'Local preview checks passed with ad hoc signatures.'
else
  echo 'Local preview checks passed with matching Developer ID app and CLI signatures.'
fi
echo 'No DMG signing or notarization check.'
