# Start the provisioned Windows workspace. Use Compose for a portable fresh install.
[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Push-Location $root
try {
    . ./scripts/env.ps1
    $base = Join-Path $env:LOCALAPPDATA 'LandlordAtlas'
    $pg = Join-Path $base 'pgsql/bin/pg_ctl.exe'
    if (!(Test-Path -LiteralPath $pg)) {
        throw 'Native PostgreSQL is unavailable. Use the Compose instructions in README.md.'
    }
    & $pg status -D "$base/data" *> $null
    if ($LASTEXITCODE -ne 0) {
        & $pg start -D "$base/data" -l "$base/postgres.log" -o '-p 55439 -h 127.0.0.1'
        if ($LASTEXITCODE) { throw 'Local PostgreSQL did not start.' }
    }
    if ($env:S3_ENDPOINT -eq '127.0.0.1:18333') { & ./scripts/start-evidence.ps1 }
    go run ./cmd/migrate
    if ($LASTEXITCODE) { throw 'Migration failed.' }
    $local = Join-Path $root '.local'
    New-Item -Force -ItemType Directory -Path $local | Out-Null
    function Test-Ready([string] $uri) {
        try { return (Invoke-WebRequest -UseBasicParsing $uri -TimeoutSec 4).StatusCode -eq 200 }
        catch { return $false }
    }
    function Start-GoService([string] $service) {
        $exe = Join-Path $local "$service-local.exe"
        go build -o $exe "./cmd/$service"
        if ($LASTEXITCODE) { throw "$service failed to build." }
        $stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
        Start-Process -FilePath $exe -WorkingDirectory $root -WindowStyle Hidden -RedirectStandardError "$local/$service-$stamp.log"
    }
    if (!(Test-Ready "$env:API_ORIGIN/api/health")) { Start-GoService 'api' }
    $workers = Get-CimInstance Win32_Process -Filter "Name LIKE 'worker%.exe'" | Where-Object {
        $_.ExecutablePath -and (Split-Path -Parent $_.ExecutablePath) -eq $local
    }
    if (!$workers) { Start-GoService 'worker' }
    $appUrl = 'http://localhost:3000'
    if (!(Test-Ready "$appUrl/api/health")) {
        Push-Location web
        try {
            if (!(Test-Path node_modules)) { npm.cmd ci; if ($LASTEXITCODE) { throw 'npm ci failed.' } }
            npm.cmd run build
            if ($LASTEXITCODE) { throw 'Frontend build failed.' }
            $env:PORT = '3000'
            $env:HOSTNAME = '127.0.0.1'
            Start-Process -FilePath (Get-Command node.exe).Source -ArgumentList '.next/standalone/server.js' -WorkingDirectory (Get-Location).Path -WindowStyle Hidden -RedirectStandardError "$local/web-local.log"
        } finally { Pop-Location }
    }
    for ($attempt = 0; $attempt -lt 20; $attempt++) {
        if (Test-Ready "$appUrl/api/health") { Write-Output "RentSay is ready at $appUrl"; return }
        Start-Sleep -Seconds 1
    }
    throw 'The frontend did not become ready. Inspect the .local logs.'
} finally { Pop-Location }
