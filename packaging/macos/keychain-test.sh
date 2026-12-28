#!/bin/bash
# A separate pair of code identifiers keeps the fixture outside WinRei's ACL.
set -euo pipefail
cd "$(dirname "$0")/../.."
source packaging/macos/signing.sh
configure_signing "$(plutil -extract CFBundleIdentifier raw packaging/macos/Info.plist).keychain-test"
stage=$(mktemp -d)
keychain="$stage/test.keychain"
cleanup() {
  if [[ -e $keychain || -e $keychain-db ]]; then security delete-keychain "$keychain"; fi
  find "$stage" -depth -delete
}
trap cleanup EXIT

build() {
  local version=$1 path=$2
  clang -Wno-deprecated-declarations -framework Foundation -framework Security \
    -framework LocalAuthentication "-DBUILD=\"$version\"" packaging/macos/keychain-test.m -o "$path"
}

for version in first rebuilt; do
  app="$stage/$version/WinRei.app"
  mkdir -p "$app/Contents/MacOS"
  cp packaging/macos/Info.plist "$app/Contents"
  plutil -replace CFBundleIdentifier -string "$app_id" "$app/Contents/Info.plist"
  build "cli-$version" "$stage/$version/winrei"
  build "app-$version" "$app/Contents/MacOS/WinRei"
  sign_component "$stage/$version/winrei" "$app_id.cli"
  sign_component "$app" "$app_id"
done
security create-keychain -p test "$keychain"

check() {
  local role=$1 version=$2 executable=winrei
  if [[ $role == app ]]; then executable=WinRei.app/Contents/MacOS/WinRei; fi
  "$stage/$version/$executable" "$role-$version" "$keychain" "$3" "$4" || {
    echo "$role-$version failed Keychain check for $3 $4" >&2
    exit 1
  }
}

check cli first add cli
check app first add app
if [[ $signer == - ]]; then
  check cli first read cli
  check app first read app
  check cli rebuilt denied cli
  check app rebuilt denied app
  check app first denied cli
  check cli first denied app
  echo 'Ad hoc control passed. Cross-build and cross-component reads were denied.'
else
  for origin in cli app; do
    for role in cli app; do
      check "$role" first read "$origin"
      check "$role" rebuilt read "$origin"
    done
  done
  build outsider "$stage/outsider"
  codesign --force --sign "$signer" --options runtime --timestamp=none --identifier "$app_id.other" "$stage/outsider"
  "$stage/outsider" outsider "$keychain" denied cli
  check app rebuilt delete cli
  check cli rebuilt delete app
  echo 'Signed clients shared synthetic items across rebuilds. Another identifier was denied.'
fi
