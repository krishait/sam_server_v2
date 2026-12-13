$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$go = 'C:\Users\artem\go-sdk\go\bin\go.exe'
$out = Join-Path $PSScriptRoot '..\net_v2\dist'
New-Item -ItemType Directory -Force -Path $out | Out-Null

$env:CGO_ENABLED = '0'
$env:GOOS = 'linux'
$env:GOARCH = 'amd64'

& $go build -trimpath -ldflags '-s -w' -o (Join-Path $out 'gogs') './cmd/gogs'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

# ready-to-run release folder (gogs_server/bin/gogs)
$kit = Join-Path $PSScriptRoot '..\gogs_server\bin'
New-Item -ItemType Directory -Force -Path $kit | Out-Null
Copy-Item (Join-Path $out 'gogs') (Join-Path $kit 'gogs') -Force

Get-Item (Join-Path $out 'gogs'), (Join-Path $kit 'gogs') | Format-Table Name, Length, LastWriteTime
