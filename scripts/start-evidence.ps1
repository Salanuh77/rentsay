# Start a loopback-only SeaweedFS instance for the local development installation.
[CmdletBinding()]
param([string]$Executable = (Join-Path $env:LOCALAPPDATA 'LandlordAtlas/tools/weed.exe'))
$ErrorActionPreference = 'Stop'
if (!(Test-Path -LiteralPath $Executable -PathType Leaf)) { throw 'Supply the path to the SeaweedFS 4.57 weed.exe binary with -Executable.' }
$directory = Join-Path $env:LOCALAPPDATA 'LandlordAtlas/evidence'
$dotenv = Join-Path $PSScriptRoot '../.env'
if (!(Test-Path -LiteralPath $dotenv)) { throw 'Create the project .env before starting local evidence storage.' }
$existing = @{}
foreach ($line in Get-Content -LiteralPath $dotenv) {
    if ($line -match '^(S3_[A-Z_]+)=(.*)$') { $existing[$Matches[1]] = $Matches[2] }
}
$settings = [ordered]@{
    S3_ENDPOINT = '127.0.0.1:18333'
    S3_BUCKET = 'atlas-private-evidence'
    S3_REGION = 'us-east-1'
    S3_TLS = 'false'
}
foreach ($name in $settings.Keys) {
    if ($existing.ContainsKey($name) -and $existing[$name] -ne $settings[$name]) {
        throw "The existing $name uses a different configuration. Keep that store and start it separately."
    }
}
function New-RandomKey {
    $buffer = New-Object byte[] 32
    $generator = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $generator.GetBytes($buffer) } finally { $generator.Dispose() }
    return [BitConverter]::ToString($buffer).Replace('-', '').ToLowerInvariant()
}
foreach ($name in 'S3_ACCESS_KEY','S3_SECRET_KEY') {
    if ($existing.ContainsKey($name)) {
        if (!$existing[$name]) { throw "$name in .env is empty." }
        $settings[$name] = $existing[$name]
    } else {
        $settings[$name] = New-RandomKey
    }
}
$missing = @($settings.Keys | Where-Object { !$existing.ContainsKey($_) } | ForEach-Object { "$_=$($settings[$_])" })
if ($missing.Count) {
    [IO.File]::AppendAllText((Resolve-Path -LiteralPath $dotenv), [Environment]::NewLine + ($missing -join [Environment]::NewLine) + [Environment]::NewLine)
}
New-Item -ItemType Directory -Force $directory | Out-Null
$config = Join-Path $directory 's3.json'
$identity = @{identities = @(@{
    name = 'atlas-evidence'
    credentials = @(@{accessKey = $settings.S3_ACCESS_KEY; secretKey = $settings.S3_SECRET_KEY})
    actions = @("Read:$($settings.S3_BUCKET)", "Write:$($settings.S3_BUCKET)", "List:$($settings.S3_BUCKET)")
})}
[IO.File]::WriteAllText($config, ($identity | ConvertTo-Json -Depth 6))
$port = Get-NetTCPConnection -State Listen -LocalPort 18333 -ErrorAction SilentlyContinue
if ($port) {
    $owner = Get-Process -Id ($port | Select-Object -First 1).OwningProcess
    if ($owner.Path -ne (Resolve-Path -LiteralPath $Executable).Path -or $port.LocalAddress -ne '127.0.0.1') {
        throw 'Port 18333 belongs to a different listener.'
    }
    Write-Output "Local evidence storage already listens on $($settings.S3_ENDPOINT)."
    return
}

$argsList = @('mini', '-dir=data', '-ip=127.0.0.1', '-ip.bind=127.0.0.1',
    '-s3.port=18333', '-s3.config=s3.json', '-s3.iam=false', '-s3.autoCreateBucket=false',
    '-s3.port.iceberg=0', '-s3.port.lance=0', '-master.port=19333', '-filer.port=18888', '-volume.port=19340',
    '-admin.ui=false', '-webdav=false', '-mq.broker=false', '-vector=false', '-master.telemetry=false',
    '-filer.disableDirListing=true', '-filer.exposeDirectoryData=false',
    '-master.volumeSizeLimitMB=32', '-volume.max=8', '-bucket=atlas-private-evidence')
# Internal filer and volume HTTP reads use signed requests, including on loopback.
$jwtNames = @('WEED_JWT_SIGNING_KEY','WEED_JWT_SIGNING_READ_KEY','WEED_JWT_FILER_SIGNING_KEY','WEED_JWT_FILER_SIGNING_READ_KEY')
$prior = @{}
try {
    # Static identities in s3.json are the only service credentials for this store.
    foreach ($name in 'AWS_ACCESS_KEY_ID','AWS_SECRET_ACCESS_KEY','AWS_SESSION_TOKEN','AWS_PROFILE','AWS_DEFAULT_PROFILE') {
        $prior[$name] = [Environment]::GetEnvironmentVariable($name)
        [Environment]::SetEnvironmentVariable($name, $null, 'Process')
    }
    foreach ($name in $jwtNames) {
        $prior[$name] = [Environment]::GetEnvironmentVariable($name)
        [Environment]::SetEnvironmentVariable($name, (New-RandomKey), 'Process')
    }
    $process = Start-Process -FilePath $Executable -ArgumentList $argsList -WorkingDirectory $directory -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $directory 'stdout.log') -RedirectStandardError (Join-Path $directory 'stderr.log')
} finally {
    foreach ($name in $prior.Keys) { [Environment]::SetEnvironmentVariable($name, $prior[$name], 'Process') }
}
$until = [DateTime]::UtcNow.AddSeconds(45)
do {
    if ($process.HasExited) { throw "SeaweedFS exited. Check $directory/stderr.log." }
    $ready = $null
    try { $ready = Invoke-WebRequest -UseBasicParsing 'http://127.0.0.1:18333/readyz' -TimeoutSec 2 } catch {}
    if ($ready.StatusCode -eq 200) {
        Write-Output "Private S3 development storage is ready on $($settings.S3_ENDPOINT) (PID $($process.Id))."
        return
    }
    Start-Sleep -Milliseconds 300
} while ([DateTime]::UtcNow -lt $until)
throw "SeaweedFS is still starting. Check $directory/stderr.log."
