#!/bin/bash
# Local previews by default. Release builds must use a Developer ID.
set -euo pipefail
[[ $(uname -sm) == 'Darwin arm64' && $# == 1 ]] || { echo 'Usage on Apple Silicon: build.sh NEW_OUTPUT_DIRECTORY' >&2; exit 2; }
mkdir "$1"
out=$(cd "$1" && pwd)
cd "$(dirname "$0")/../.."
source packaging/macos/signing.sh
configure_signing "$(plutil -extract CFBundleIdentifier raw packaging/macos/Info.plist)"
volume='WinRei Preview'
if [[ -n ${WINREI_VERSION:-} ]]; then
  [[ $WINREI_VERSION =~ ^v([0-9]+\.[0-9]+\.[0-9]+)-alpha\.([1-9][0-9]*)$ ]] || exit 1
  version=${BASH_REMATCH[1]}
  build_number=${BASH_REMATCH[2]}
  if [[ $signer != - ]]; then volume="WinRei $WINREI_VERSION"; fi
fi
# File providers may add Finder metadata to app bundles during signing.
# Stage and sign on the local temporary volume before creating the image.
stage=$(mktemp -d)
trap 'find "$stage" -depth -delete' EXIT
app="$stage/image/WinRei.app"
resources="$app/Contents/Resources"
icons="$stage/WinRei.iconset"
mkdir -p "$app/Contents/MacOS" "$resources/skill" "$icons"
cp packaging/macos/Info.plist "$app/Contents/"
if [[ -n ${WINREI_VERSION:-} ]]; then
  plutil -replace CFBundleShortVersionString -string "$version" "$app/Contents/Info.plist"
  plutil -replace CFBundleVersion -string "$build_number" "$app/Contents/Info.plist"
  plutil -insert WinReiVersion -string "$WINREI_VERSION" "$app/Contents/Info.plist"
fi
plutil -lint "$app/Contents/Info.plist"
while IFS='|' read -r language text; do
  mkdir "$resources/$language.lproj"
  printf '"NSLocalNetworkUsageDescription" = "%s";\n' "$text" > "$resources/$language.lproj/InfoPlist.strings"
done <<'END'
ko|연결할 WinRei Host가 실행 중인 주변 Windows PC를 찾습니다.
ja|WinRei Hostが動いている近くのWindows PCを探して接続します。
zh-Hans|查找附近运行 WinRei Host 的 Windows PC 并进行连接。
zh-Hant|尋找附近執行 WinRei Host 的 Windows PC 並進行連線。
END
cp skills/winrei/SKILL.md "$resources/skill/"
for size in 16 32 128 256 512; do
  for scale in 1 2; do
    suffix=""
    if [[ $scale == 2 ]]; then suffix=@2x; fi
    artwork=docs/design/assets/logo/app-icon-macos.svg
    if ((size * scale <= 32)); then artwork=packaging/macos/small.svg; fi
    sips -s format png -Z "$((size * scale))" "$artwork" \
      --out "$icons/icon_${size}x${size}${suffix}.png" >/dev/null
  done
done
iconutil -c icns -o "$resources/WinRei.icns" "$icons"
export MACOSX_DEPLOYMENT_TARGET=14.0 CGO_ENABLED=1 GOOS=darwin GOARCH=arm64
build=(go build -mod=readonly -tags mygo_noinspector,winrei_sync,winrei_uia -trimpath -ldflags '-s -w')
if [[ -n ${WINREI_VERSION:-} ]]; then build+=(-buildvcs=true); fi
"${build[@]}" -o "$resources/winrei" ./cmd/winrei
"${build[@]}" -o "$app/Contents/MacOS/WinRei" ./cmd/winrei-app
{
  cat LICENSE internal/design/assets/OFL.txt "$(go env GOROOT)/LICENSE"
  go list -mod=readonly -tags mygo_noinspector,winrei_sync,winrei_uia -deps \
    -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/winrei ./cmd/winrei-app |
    sort -u |
  while read -r name ver dir; do
    [[ -n "$name" ]] || continue
    printf '\n%s %s\n' "$name" "$ver"
    if [[ -f "$dir/LICENSE" ]]; then cat "$dir/LICENSE"; else cat "$dir/LICENSE.txt"; fi
    if [[ -f "$dir/NOTICE" ]]; then cat "$dir/NOTICE"; fi
    if [[ "$name" == go.dedis.ch/fixbuf ]]; then cat packaging/licenses/fixbuf.txt; fi
  done
} > "$resources/Notices.txt"
cp "$resources/Notices.txt" "$out/NOTICES.txt"
sign_component "$resources/winrei" "$app_id.cli"
sign_component "$app" "$app_id"
# Finder layout without launching Finder or requesting Automation permission.
python3 -m venv "$stage/dmg"
"$stage/dmg/bin/python" -m pip --isolated --disable-pip-version-check install -q \
  --only-binary=:all: --require-hashes -r packaging/macos/dmg-requirements.txt
for width in 540 1080; do
  suffix=""
  if [[ $width == 1080 ]]; then suffix=@2x; fi
  sips -s format png -Z "$width" packaging/macos/background.svg \
    --out "$stage/background$suffix.png" >/dev/null
done
"$stage/dmg/bin/python" -m dmgbuild -s packaging/macos/dmg.py \
  -D "app=$app" -D "background=$stage/background.png" "$volume" "$out/WinRei.dmg"
if [[ -n ${WINREI_VERSION:-} && $signer != - ]]; then
  codesign --sign "$signer" --timestamp "$out/WinRei.dmg"
fi
hdiutil verify "$out/WinRei.dmg"
