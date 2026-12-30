# Packs the Chocolatey package of one release: ./build.ps1 1.1.0
param([Parameter(Mandatory)][string]$Version)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$base = "https://github.com/automatio-co/cli/releases/download/v$Version"
$zip = 'automatio_windows_amd64.zip'
$dir = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory $dir | Out-Null
Invoke-WebRequest "$base/$zip" -OutFile "$dir/$zip"
Invoke-WebRequest "$base/checksums.txt" -OutFile "$dir/checksums.txt"
$want = ((Get-Content "$dir/checksums.txt") -match [regex]::Escape($zip) | Select-Object -First 1).Split(' ')[0]
$got = (Get-FileHash "$dir/$zip" -Algorithm SHA256).Hash.ToLower()
if (-not $want -or $want -ne $got) { throw "checksum of $zip is $got, the release says $want" }
Expand-Archive "$dir/$zip" "$dir/out"
Copy-Item "$dir/out/automatio.exe" tools/
$exe = (Get-FileHash tools/automatio.exe -Algorithm SHA256).Hash.ToLower()
"From: https://github.com/automatio-co/cli/blob/v$Version/LICENSE`n`n" + (Get-Content -Raw "$dir/out/LICENSE") | Set-Content -Encoding utf8 tools/LICENSE.txt
@"
VERIFICATION

Verification is intended to assist the Chocolatey moderators and community in verifying that this package's contents are trustworthy.

This package is published by Automatio, the maker of the program.

1. Download $base/$zip
   SHA256 of the zip file: $got
   The same value is in $base/checksums.txt
2. Unpack it. automatio.exe in the zip file and in this package are the same file.
   SHA256 of automatio.exe: $exe
   Compare with: Get-FileHash automatio.exe -Algorithm SHA256
3. The zip file has a build attestation of GitHub Actions:
   gh attestation verify $zip --repo automatio-co/cli

LICENSE.txt is a copy of https://github.com/automatio-co/cli/blob/v$Version/LICENSE
"@ | Set-Content -Encoding utf8 tools/VERIFICATION.txt
choco pack automatio.nuspec --version $Version
if ($LASTEXITCODE) { throw 'choco pack failed' }
