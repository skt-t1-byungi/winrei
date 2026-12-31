# Prepare an alpha

[Release](../.github/workflows/release.yml) builds both installers from one
reviewed commit and saves a **draft**. The owner publishes it after testing.
[Pages](../.github/workflows/pages.yml) then checks the public files and
updates the [website](../site/README.md) in its five languages and `/install.md`. A push or pull
request can test these steps but cannot publish a release or site.

## Configure once

Restrict the GitHub environment `release-signing` to the **branch** `main`. Review
workflows, scripts and dependencies before signing. A signed build can
access existing pairing keys. Use only the owner's approved Developer ID
team. Set these **environment secrets** in GitHub settings, never in a
workflow file, issue or message.

| Name | Value |
|---|---|
| `MAC_P12_BASE64` | Base64 of the password-protected Developer ID Application certificate and private key in PKCS#12 format |
| `MAC_P12_PASSWORD` | Password for that export |
| `MAC_SIGN_IDENTITY` | Uppercase 40-character certificate fingerprint from the [signing Mac](macos/README.md) |
| `NOTARY_KEY_BASE64` | Base64 of an App Store Connect team API key (.p8) for notarization |
| `NOTARY_KEY_ID` | Key ID |
| `NOTARY_ISSUER` | Issuer ID |

The signing job uses a temporary keychain on a GitHub-hosted Mac.
A real run submits the signed image to Apple. Keep private vulnerability
reporting on, because [SECURITY.md](../SECURITY.md) points to it. GitHub Pages uses
**GitHub Actions** as source and `winrei.byungi.dev` as the verified custom
domain, with HTTPS enforced and a `CNAME` record that points to
`skt-t1-byungi.github.io`. The `github-pages` environment deploys from the tags `v*` and the branch `main`.

## Run

1. Choose **Actions → Release → Run workflow**, select `main` and enter a
   new version such as `v0.1.0-alpha.1`. The Mac version is `0.1.0`, build
   `1`. Both downloads and the notices refer to that release, and the Windows file
   properties show it. No number in it may exceed 65535.
2. With **rehearse** enabled on a private repository, the workflow uses
   an ad hoc Mac preview. It exercises both native jobs and assembly without
   Apple credentials, upload to Apple, draft or tag. This still uses hosted
   runner time. For a quick local check use `packaging/release/test.sh`.
3. For a real candidate leave **rehearse** off. Confirm that the run
   completed, then open its draft under **Releases**. Compare all three
   hashes with the run summary and record the commit and results in the
   [acceptance record](../docs/acceptance.md#evidence-record). Verify the
   downloaded DMG, the unsigned Windows installer, notices and both agent
   flows on clean devices. Complete the [human security review](../SECURITY.md#known-limits)
   and the [release checks](../docs/acceptance.md#release-gates).
4. Only after owner approval, use **Publish release** in GitHub as the
   owner. Keep **pre-release** checked. Preserve the target, tag, files
   and the two lines starting with `Source commit` and `SHA256SUMS digest`.
   Publishing a draft triggers Pages without rebuilding either installer.
   Verify the live domain and both downloads while signed out.

Publishing builds the website from the tagged commit. To put a later change of its
text online without a release, choose **Actions → Release checks and Pages → Run
workflow** on `main` as the owner. The downloads stay those of the newest public
release, so leave out what that release can't do yet.

A failed check leaves the site untouched. A published release remains visible
even if Pages fails. For a transient Pages problem fix the configuration and
rerun the failed job for the current release. If the package changes, make a
fresh version and repeat QA. Never replace published bytes. A partial draft
after an upload failure must stay unpublished.

Pull requests and pushes to `main` run only the Linux checks when the changed
files match the [Pages filters](../.github/workflows/pages.yml). To check one
platform, open **Actions**, select **Mac preview** or **Windows**, choose
**Run workflow** and select the branch. **Release** runs both platform checks
and requires both to pass before assembling the installers, including during
rehearsals.
