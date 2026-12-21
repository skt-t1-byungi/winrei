# Produce an unsigned private preview in a new folder outside the checkout.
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
    go build -mod=readonly -buildvcs=true -trimpath -tags mygo_noinspector -ldflags '-H windowsgui -s -w' -o $exe ./cmd/winrei-host
    if ($LASTEXITCODE) { throw 'Build failed.' }
    $info = go version -m $exe
    if ($LASTEXITCODE -or -not ($info -match 'vcs.modified=false')) { throw 'Missing clean build provenance.' }
    $info[0] = $info[0].Replace($exe,'WinRei-Setup.exe')
    $info | Set-Content -Encoding utf8 "$out/BUILD.txt"
    $licenses = [ordered]@{
        'WinRei' = "$repo/LICENSE"
        'Go' = "$(go env GOROOT)/LICENSE"
        'WinRei Display' = "$repo/internal/host/hostui/assets/OFL.txt"
    }
    $modules = go list -mod=readonly -tags mygo_noinspector -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Version}}|{{.Module.Dir}}{{end}}{{end}}' ./cmd/winrei-host
    if ($LASTEXITCODE) { throw 'Dependency enumeration failed.' }
    foreach ($line in ($modules | Sort-Object -Unique)) {
        if (!$line) { continue }
        $label, $dir = $line.Split('|')
        $licenses[$label] = "$dir/LICENSE"
        if ($label -like 'github.com/go-text/typesetting *') { $licenses['HarfBuzz'] = "$dir/harfbuzz/LICENSE" }
        if ($label -like 'github.com/egoist/mygo *') { $licenses['MyGo shader'] = "$dir/internal/shader/LICENSE" }
    }
    foreach ($entry in $licenses.GetEnumerator()) {
        $text = Get-Content -Raw -Encoding utf8 -LiteralPath $entry.Value
        "----- $($entry.Key) -----",$text | Add-Content -Encoding utf8 "$out/NOTICES.txt"
    }
    'Unsigned Windows preview. Windows may warn or block execution. Respect device policy. No Mac access in this build.' |
        Set-Content -Encoding utf8 "$out/README.txt"
    Get-ChildItem -File -LiteralPath $out | Sort-Object Name | ForEach-Object {
        "$((Get-FileHash -Algorithm SHA256 -LiteralPath $_.FullName).Hash)  $($_.Name)"
    } | Set-Content -Encoding utf8 "$out/SHA256SUMS"
} finally {
    $env:CGO_ENABLED = $previous
    Pop-Location
}
