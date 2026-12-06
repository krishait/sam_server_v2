$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$go = 'C:\Users\artem\go-sdk\go\bin\go.exe'
if (-not (Test-Path $go)) { $go = 'go' }
New-Item -ItemType Directory -Force -Path 'dist' | Out-Null

$env:CGO_ENABLED = '0'
$env:GOOS = 'linux'
$env:GOARCH = 'amd64'
$v = '2.0.0-' + (Get-Date -Format 'yyyyMMdd')
$f = "-s -w -X main.version=$v"

& $go build -trimpath -ldflags "$f -X samsdk/internal/admin.Version=$v" -o 'dist/billing' './cmd/billing'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& $go build -trimpath -ldflags '-s -w' -o 'dist/billingctl' './cmd/billingctl'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& $go build -trimpath -ldflags $f -o 'dist/logd' './cmd/logd'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& $go build -trimpath -ldflags $f -o 'dist/hestia' './cmd/hestia'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Get-ChildItem 'dist' | Format-Table Name, Length
