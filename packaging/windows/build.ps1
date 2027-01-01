# Produce the unsigned setup file in a new folder outside the checkout.
[CmdletBinding()]
param([Parameter(Mandatory)][string]$OutputDirectory)
$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path "$PSScriptRoot/../..").Path
$out = [IO.Path]::GetFullPath($OutputDirectory)
if ($out.StartsWith("$repo\", [StringComparison]::OrdinalIgnoreCase) -or (Test-Path -LiteralPath $out)) {
    throw 'Use a new directory outside the checkout.'
}
$previous = $env:CGO_ENABLED
Push-Location $repo
try {
    $env:CGO_ENABLED = '0'
    if ((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64') { throw 'Build on Windows x64.' }
    if (git status --porcelain) { throw 'Build from a clean checkout.' }
    if ($LASTEXITCODE) { throw 'Git status failed.' }
    New-Item -ItemType Directory -Path $out | Out-Null
    $exe = Join-Path $out 'WinRei-Setup.exe'
    $link = '-H windowsgui -s -w'
    if ($env:WINREI_VERSION) {
        if ($env:WINREI_VERSION -cnotmatch '^v[0-9]+\.[0-9]+\.[0-9]+-alpha\.[0-9]+$') { throw 'Invalid release version.' }
        $link += " -X github.com/skt-t1-byungi/winrei/internal/host/setup.displayVersion=$($env:WINREI_VERSION.Substring(1))"
    }
    go build -mod=readonly -buildvcs=true -trimpath -tags 'mygo_noinspector,winrei_sync,winrei_uia' -ldflags $link -o $exe ./cmd/winrei-host
    if ($LASTEXITCODE) { throw 'Build failed.' }
    $product = '0.0.1-preview'
    if ($env:WINREI_VERSION) {
        # Keep the tracked preview object and Git provenance intact.
        $preview = Join-Path $out 'preview.exe'
        Move-Item -LiteralPath $exe -Destination $preview
        go -C tools/mygo run -mod=readonly ./winres -exe $preview -out $exe
        if ($LASTEXITCODE) { throw 'Embedding the release resources failed.' }
        Remove-Item -LiteralPath $preview
        $product = $env:WINREI_VERSION.Substring(1)
    }
    $version = (Get-Item -LiteralPath $exe).VersionInfo
    if ($version.ProductName -ne 'WinRei' -or $version.FileDescription -ne 'WinRei Host' -or
        $version.ProductVersion -ne $product -or !$version.FileVersion) {
        throw 'Unexpected Windows file properties.'
    }
    # The preview's two guides describe an unsigned executable. Check the
    # produced file before running it and keep the observation with the build.
    $signature = Get-AuthenticodeSignature -LiteralPath $exe -ErrorAction Stop
    if ($signature.Status -ne 'NotSigned' -or $null -ne $signature.SignerCertificate) {
        throw 'Unexpected signature status. Review the installer and its publisher disclosure.'
    }
    $info = go version -m $exe
    if ($LASTEXITCODE -or -not ($info -match 'vcs.modified=false')) { throw 'Missing clean build provenance.' }
    $info[0] = $info[0].Replace($exe,'WinRei-Setup.exe')
    $info | Set-Content -Encoding utf8 "$out/BUILD.txt"
    "Authenticode=$($signature.Status)" | Add-Content -Encoding utf8 "$out/BUILD.txt"
    $licenses = [ordered]@{
        'WinRei' = "$repo/LICENSE"
        'Go' = "$(go env GOROOT)/LICENSE"
        'WinRei Display' = "$repo/internal/design/assets/OFL.txt"
    }
    $modules = go list -mod=readonly -tags 'mygo_noinspector,winrei_sync,winrei_uia' -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Version}}|{{.Module.Dir}}{{end}}{{end}}' ./cmd/winrei-host
    if ($LASTEXITCODE) { throw 'Dependency enumeration failed.' }
    foreach ($line in ($modules | Sort-Object -Unique)) {
        if (!$line) { continue }
        $label, $dir = $line.Split('|')
        $licenses[$label] = "$dir/LICENSE"
        if (Test-Path -LiteralPath "$dir/NOTICE" -PathType Leaf) { $licenses["$label NOTICE"] = "$dir/NOTICE" }
        if ($label -like 'github.com/go-text/typesetting *') { $licenses['HarfBuzz'] = "$dir/harfbuzz/LICENSE" }
        if ($label -like 'github.com/egoist/mygo *') { $licenses['MyGo shader'] = "$dir/internal/shader/LICENSE" }
        if ($label -like 'go.dedis.ch/fixbuf *') { $licenses['fixbuf notice and GPL-3.0'] = "$repo/packaging/licenses/fixbuf.txt" }
    }
    foreach ($entry in $licenses.GetEnumerator()) {
        $text = Get-Content -Raw -Encoding utf8 -LiteralPath $entry.Value
        "----- $($entry.Key) -----",$text | Add-Content -Encoding utf8 "$out/NOTICES.txt"
    }
    Copy-Item -LiteralPath "$repo/packaging/windows/guide.txt" -Destination "$out/README.txt"
    $report = & $exe --self-check | Out-String
    if ($LASTEXITCODE) { throw 'Packaged Host self-check failed.' }
    $check = ConvertFrom-Json -InputObject $report
    if ($check.Scope -ne 'local-only' -or $check.Exit -ne 0 -or
        $check.InputID -ne '8f86eb2161c9b83f388937b7f29596fc0bf46d3a31a4e51a39a99a5e53921c3c' -or
        !$check.Lease -or !$check.Retired -or !$check.Readback -or !$check.Lookup -or !$check.DuplicateBlocked -or !$check.Pause -or !$check.Revocation) {
        throw 'Incomplete local Host evidence.'
    }
    Get-ChildItem -File -LiteralPath $out | Sort-Object Name | ForEach-Object {
        "$((Get-FileHash -Algorithm SHA256 -LiteralPath $_.FullName).Hash)  $($_.Name)"
    } | Set-Content -Encoding utf8 "$out/SHA256SUMS"
} finally {
    $env:CGO_ENABLED = $previous
    Pop-Location
}
