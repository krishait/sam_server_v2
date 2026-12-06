$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$go = 'C:\Users\artem\go-sdk\go\bin\go.exe'
New-Item -ItemType Directory -Force -Path 'dist' | Out-Null

$env:CGO_ENABLED = '0'
$env:GOOS = 'linux'
$env:GOARCH = 'amd64'

& $go build -trimpath -ldflags '-s -w' -o 'dist/wdb2sqlite' './cmd/wdb2sqlite'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

& $go build -trimpath -ldflags '-s -w' -o 'dist/dbproxy' './cmd/dbproxy'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

& $go build -trimpath -ldflags '-s -w' -o 'dist/samnet' './cmd/samnet'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

& $go build -trimpath -ldflags '-s -w' -o 'dist/gsbot' './cmd/gsbot'
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Get-ChildItem 'dist' | Format-Table Name, Length
