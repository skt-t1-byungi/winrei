#!/bin/bash
# Only the owner-dispatched signing job on an ephemeral GitHub runner.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && ${GITHUB_EVENT_NAME:-} == workflow_dispatch &&
   ${GITHUB_REF:-} == refs/heads/main && ${RUNNER_ENVIRONMENT:-} == github-hosted ]] || exit 1
: "${RUNNER_TEMP:?}" "${WINREI_VERSION:?}" "${WINREI_SIGN_IDENTITY:?}"
: "${P12_BASE64:?}" "${P12_PASSWORD:?}" "${NOTARY_KEY_BASE64:?}" "${NOTARY_KEY_ID:?}" "${NOTARY_ISSUER:?}"
umask 077
private=$(mktemp -d "$RUNNER_TEMP/credentials.XXXXXXXX")
chain="$private/signing.keychain-db"
cleanup() {
  security delete-keychain "$chain" >/dev/null 2>&1 || true
  rm -rf "$private"
}
trap cleanup EXIT
password=$(openssl rand -hex 32)
printf %s "$P12_BASE64" | base64 -D > "$private/identity.p12"
printf %s "$NOTARY_KEY_BASE64" | base64 -D > "$private/notary.p8"
unset P12_BASE64 NOTARY_KEY_BASE64
security create-keychain -p "$password" "$chain"
security unlock-keychain -p "$password" "$chain"
security import "$private/identity.p12" -k "$chain" -P "$P12_PASSWORD" -T /usr/bin/codesign
unset P12_PASSWORD
rm "$private/identity.p12"
security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$chain" >/dev/null
security list-keychains -d user -s "$chain"
umask 022

out="$RUNNER_TEMP/mac"
packaging/macos/build.sh "$out"
xcrun notarytool submit "$out/WinRei.dmg" \
  --key "$private/notary.p8" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER" \
  --wait --timeout 15m --output-format json > "$private/result.json"
jq -e '.status == "Accepted"' "$private/result.json"
rm "$private/notary.p8"
xcrun stapler staple "$out/WinRei.dmg"
packaging/macos/verify.sh "$out/WinRei.dmg"
