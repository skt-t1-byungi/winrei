# Mac preview signing

For a distributable DMG use the [release workflow](../README.md).
Leave `WINREI_VERSION` unset for the private checks below.

Building the disk image requires Python 3.11 or newer with `venv` and pip.
The build installs hash-pinned wheels in its temporary directory. It needs
access to PyPI on the first build. Finder and Apple Events are not used.
The mounted volume carries the app icon and a drag-to-Applications layout.
A downloaded DMG file can still show the system disk-image icon.

[Build prerequisites](../../docs/development.md#mac-preview) · CON-02, CON-03, PKG-05 · AT-04, AT-06, AT-19

For a private build that keeps new pairings across rebuilds, select one
**Developer ID Application** certificate you control. Run the following on
the signing Mac, from the repository root. Replace the placeholder with the
40-character uppercase fingerprint from the first command. Keep the identity
local. Only sign reviewed code, since a signed rebuild can read these keys.

```sh
security find-identity -v -p codesigning
export WINREI_SIGN_IDENTITY='<certificate SHA-1>'
out=$(mktemp -d)
packaging/macos/build.sh "$out/package"
packaging/macos/verify.sh "$out/package/WinRei.dmg"
packaging/macos/keychain-test.sh
```

Use the same selection for build and verification. An empty or invalid value
fails. `unset WINREI_SIGN_IDENTITY` selects the usual ad hoc preview and
the negative control in the Keychain test. Plain `go build` does not run
these scripts. Private builds omit timestamping, DMG signing and notarization.

The app keeps its bundle identifier. Its standalone CLI adds `.cli`.
Both use the [same designated requirement](https://developer.apple.com/library/archive/documentation/Security/Conceptual/CodeSigningGuide/Procedures/Procedures.html)
for the file-based Keychain. It accepts only those two identifiers signed by
the same Developer ID team. The verifier also checks the selected certificate
and each component's own identifier. No custom Keychain ACL is needed.

The test compiles two versions of a CLI and an app fixture using WinRei's
native Keychain code, separate test identifiers and a disposable keychain.
It checks reads in both directions across builds, cross-deletion, and denial
for another identifier on the same team. It does not pair with a PC or
exercise the production UI. For a physical check, pair a test PC with one
signed component, check readiness with the other, then rebuild, update both
components and check the same PC again without a new code. Confirm removal
from both lists after disconnecting.

## Pair an ad hoc build

The app and the CLI of an ad hoc build cannot read each other's keys. To use the CLI,
skip pairing in the app and run this in your own zsh terminal. The code stays out of
the command history. Use the same CLI for everything after that.

```zsh
(
  read -r 'pc_address?PC address: ' || exit 1
  read -rs 'pair_code?Connection code: ' || exit 1
  printf '\n' >&2
  printf '%s\n' "$pair_code" | winrei pair --code-stdin "$pc_address"
)
```

## Existing ad hoc pairings

A new signature cannot inherit an ad hoc key. Keep the original binary.
If available, disconnect with that exact copy while the PC is online and
confirm removal on the PC. Otherwise remove the older Mac entry on the PC
using its key fingerprint to distinguish it from a new grant. Pair again
with the signed app or its bundled CLI. Pairing again alone may leave the
old grant active. Do not copy keys, loosen permissions or delete unrelated
Keychain items.
