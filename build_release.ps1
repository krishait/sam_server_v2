$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot

Write-Host '=== Building net_v2 (linux/amd64) ==='
& (Join-Path $root 'net_v2\build.ps1')
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host '=== Building gogs (linux/amd64) ==='
& (Join-Path $root 'gogs\build.ps1')
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host '=== Building sdk_v2 (linux/amd64) ==='
& (Join-Path $root 'sdk_v2\build.ps1')
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$rel = Join-Path $root 'gogs_server'
$binDir = Join-Path $rel 'bin'
New-Item -ItemType Directory -Force -Path $binDir | Out-Null

foreach ($name in @('samnet', 'wdb2sqlite', 'dbproxy', 'gsbot')) {
    Copy-Item (Join-Path $root "net_v2\dist\$name") (Join-Path $binDir $name) -Force
}

# gogs\build.ps1 already places the fresh gogs binary in gogs_server\bin\gogs.

New-Item -ItemType Directory -Force -Path (Join-Path $rel 'SDK\billing') | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $rel 'SDK\logd') | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $rel 'SDK\hestia') | Out-Null

Copy-Item (Join-Path $root 'sdk_v2\dist\billing')    (Join-Path $rel 'SDK\billing\billing') -Force
Copy-Item (Join-Path $root 'sdk_v2\dist\billingctl') (Join-Path $rel 'SDK\billing\billingctl') -Force
Copy-Item (Join-Path $root 'sdk_v2\dist\logd')       (Join-Path $rel 'SDK\logd\logd') -Force
Copy-Item (Join-Path $root 'sdk_v2\dist\hestia')     (Join-Path $rel 'SDK\hestia\hestia') -Force

Write-Host '=== Release binaries updated in gogs_server/ ==='
Get-ChildItem $binDir, (Join-Path $rel 'SDK\billing'), (Join-Path $rel 'SDK\logd'), (Join-Path $rel 'SDK\hestia') -File |
    Where-Object { $_.Extension -notin '.example', '.xml', '.gz' } |
    Format-Table DirectoryName, Name, Length, LastWriteTime
