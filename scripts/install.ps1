param([string]$Version = 'latest', [string]$InstallDir = $env:JSA_INSTALL_DIR)
$ErrorActionPreference = 'Stop'
if (!$InstallDir) { $InstallDir = Join-Path $env:LOCALAPPDATA 'Programs\jsa' }
$arch = [Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
if ($arch -eq 'x64') { $arch = 'amd64' }
if ($env:OS -ne 'Windows_NT' -or $arch -notin 'amd64','arm64') { throw 'Unsupported platform' }
$pattern = '\d+\.\d+\.\d+(-(beta|rc)\.\d+)?'
$base = 'https://github.com/bovinphang/jumpserver-agent-cli/releases'
if ($Version -eq 'latest') {
    $url = "$base/latest/download"
} else {
    $Version = $Version -creplace '^v',''
    if ($Version -cnotmatch "^$pattern$") { throw 'Invalid version' }
    $url = "$base/download/v$Version"
}
[IO.Directory]::CreateDirectory($InstallDir) | Out-Null
$InstallDir = (Resolve-Path -LiteralPath $InstallDir).Path
$tmp = Join-Path $InstallDir ([IO.Path]::GetRandomFileName())
New-Item -ItemType Directory -Path $tmp | Out-Null
function Get-JsaAsset([string]$Name) {
    $file = Join-Path $tmp $Name
    if ($env:JSA_RELEASE_DIR) {
        Copy-Item -LiteralPath (Join-Path $env:JSA_RELEASE_DIR $Name) -Destination $file
    } else {
        curl.exe -q -fsSL --proto '=https' --max-time 180 -o $file "$url/$Name"
        if ($LASTEXITCODE) { throw 'Download failed' }
    }
}
try {
    Get-JsaAsset 'checksums.txt'
    $wanted = if ($Version -eq 'latest') { $pattern } else { [regex]::Escape($Version) }
    $regex = "^(?<hash>[a-f0-9]{64})\s+(?<asset>jsa-(?<v>$wanted)-windows-$arch\.zip)$"
    $rows = @(Get-Content -LiteralPath (Join-Path $tmp 'checksums.txt') | Where-Object { $_ -cmatch $regex })
    if ($rows.Count -ne 1 -or $rows[0] -cnotmatch $regex) { throw 'Invalid checksum manifest' }
    $Version = $Matches.v
    $name = $Matches.asset
    $expected = $Matches.hash
    $url = "$base/download/v$Version"
    Get-JsaAsset $name
    $file = Join-Path $tmp $name
    if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $expected) { throw 'SHA-256 mismatch' }
    tar.exe -xf $file -C $tmp jsa.exe
    if ($LASTEXITCODE) { throw 'Extraction failed' }
    $candidate = Join-Path $tmp 'jsa.exe'
    $actual = & $candidate version
    if ($LASTEXITCODE -or "$actual" -cne "jsa $Version") { throw 'Version mismatch' }
    & $candidate doctor --check-storage | Out-Null
    if ($LASTEXITCODE) { throw 'Incompatible local data' }
    $dest = Join-Path $InstallDir 'jsa.exe'
    if ([IO.File]::Exists($dest)) { [IO.File]::Replace($candidate, $dest, (Join-Path $tmp 'backup')) }
    else { [IO.File]::Move($candidate, $dest) }
} finally {
    Remove-Item -LiteralPath $tmp -Recurse -Force
}
if ($InstallDir -notin ($env:Path -split ';')) { Write-Host "Add $InstallDir to PATH" }
Write-Host "Installed jsa $Version. Run jsa doctor."
