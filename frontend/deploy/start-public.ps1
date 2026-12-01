param([switch]$NoBuild)
$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$composeFile = Join-Path $PSScriptRoot 'compose.yaml'
$runtimeFile = Join-Path $PSScriptRoot '.env.local'
$backendCompose = Join-Path $repoRoot 'backend/integration/compose.yaml'
$backendEnv = Join-Path $repoRoot 'backend/integration/.env'

if (!(Test-Path -LiteralPath $backendEnv)) { throw 'Prepare and start the isolated integration backend first.' }
if (!(Test-Path -LiteralPath $runtimeFile)) {
    [System.IO.File]::WriteAllText($runtimeFile, "EMPLOYEE_PUBLIC_ORIGIN=`n", [System.Text.UTF8Encoding]::new($false))
}
$proxyArgs = @('compose', '--env-file', $runtimeFile, '-f', $composeFile)
if (!$NoBuild) {
    docker @proxyArgs build employee
    if ($LASTEXITCODE -ne 0) { throw 'PWA image build failed.' }
}
docker @proxyArgs up -d --wait employee
if ($LASTEXITCODE -ne 0) { throw 'Reverse proxy did not become healthy. Check the backend Docker network.' }
docker @proxyArgs up -d tunnel
if ($LASTEXITCODE -ne 0) { throw 'Cloudflare tunnel startup failed.' }

$deadline = [DateTime]::UtcNow.AddSeconds(90)
$origin = $null
do {
    $logs = docker @proxyArgs logs --no-color --tail 200 tunnel 2>&1 | Out-String
    $urls = [regex]::Matches($logs, 'https://[a-z0-9-]+\.trycloudflare\.com')
    if ($urls.Count -gt 0) { $origin = $urls[$urls.Count - 1].Value; break }
    Start-Sleep -Seconds 2
} while ([DateTime]::UtcNow -lt $deadline)
if (!$origin) { throw 'No HTTPS tunnel URL received. Inspect tunnel logs; local proxy remains available.' }

# Persist the discovered origin separately; never change backend .env or secrets.
$settings = Get-Content -LiteralPath $runtimeFile | Where-Object { $_ -notmatch '^EMPLOYEE_PUBLIC_ORIGIN=' }
$settings = @($settings) + ('EMPLOYEE_PUBLIC_ORIGIN=' + $origin)
[System.IO.File]::WriteAllLines($runtimeFile, $settings, [System.Text.UTF8Encoding]::new($false))
$env:EMPLOYEE_PUBLIC_ORIGIN = $origin
docker compose --env-file $backendEnv --env-file $runtimeFile -f $backendCompose up -d --no-deps --wait backend
if ($LASTEXITCODE -ne 0) { throw 'Backend origin update failed; do not share the tunnel URL until this succeeds.' }
[System.IO.File]::WriteAllText((Join-Path $PSScriptRoot 'public-url.txt'), $origin, [System.Text.UTF8Encoding]::new($false))
Write-Output ('Employee PWA HTTPS URL: ' + $origin)
