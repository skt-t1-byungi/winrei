#!/bin/bash
# Private Apple Silicon preview only. No upload or system installation.
set -euo pipefail
[[ $(uname -sm) == 'Darwin arm64' && $# == 1 ]] || { echo 'Usage on Apple Silicon: build.sh NEW_OUTPUT_DIRECTORY' >&2; exit 2; }
mkdir "$1"
out=$(cd "$1" && pwd)
cd "$(dirname "$0")/../.."
source packaging/macos/signing.sh
configure_signing "$(plutil -extract CFBundleIdentifier raw packaging/macos/Info.plist)"
# File providers may add Finder metadata to app bundles during signing.
# Stage and sign on the local temporary volume before creating the image.
stage=$(mktemp -d)
trap 'find "$stage" -depth -delete' EXIT
app="$stage/image/WinRei.app"
resources="$app/Contents/Resources"
icons="$out/WinRei.iconset"
mkdir -p "$app/Contents/MacOS" "$resources/skill" "$resources/ko.lproj" "$icons"
cp packaging/macos/Info.plist "$app/Contents/"
plutil -lint "$app/Contents/Info.plist"
printf '%s\n' '"NSLocalNetworkUsageDescription" = "연결할 WinRei Host가 실행 중인 주변 Windows PC를 찾습니다.";' > "$resources/ko.lproj/InfoPlist.strings"
cp skills/winrei/SKILL.md "$resources/skill/"
for size in 16 32 128 256 512; do
  for scale in 1 2; do
    suffix=""
    if [[ $scale == 2 ]]; then suffix=@2x; fi
    rsvg-convert -w "$((size * scale))" -o "$icons/icon_${size}x${size}${suffix}.png" docs/design/assets/logo/app-icon-macos.svg
  done
done
iconutil -c icns -o "$resources/WinRei.icns" "$icons"
export MACOSX_DEPLOYMENT_TARGET=14.0 CGO_ENABLED=1 GOOS=darwin GOARCH=arm64
build=(go build -mod=readonly -tags mygo_noinspector -trimpath -ldflags '-s -w')
"${build[@]}" -o "$resources/winrei" ./cmd/winrei
"${build[@]}" -o "$app/Contents/MacOS/WinRei" ./cmd/winrei-app
go list -mod=readonly -tags mygo_noinspector -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/winrei ./cmd/winrei-app | sort -u > "$out/modules.txt"
{
  cat LICENSE
  cat internal/design/assets/OFL.txt
  cat "$(go env GOROOT)/LICENSE"
  while read -r name ver dir; do
    [[ -n "$name" ]] || continue
    printf '\n%s %s\n' "$name" "$ver"
    if [[ -f "$dir/LICENSE" ]]; then cat "$dir/LICENSE"; else cat "$dir/LICENSE.txt"; fi
    if [[ -f "$dir/NOTICE" ]]; then cat "$dir/NOTICE"; fi
    if [[ "$name" == go.dedis.ch/fixbuf ]]; then cat packaging/licenses/fixbuf.txt; fi
  done < "$out/modules.txt"
} > "$resources/Notices.txt"
sign_component "$resources/winrei" "$app_id.cli"
sign_component "$app" "$app_id"
ln -s /Applications "$stage/image/Applications"
hdiutil create -quiet -format UDZO -volname 'WinRei Preview' -srcfolder "$stage/image" "$out/WinRei.dmg"
hdiutil verify "$out/WinRei.dmg"
