param([ValidateRange(1024, 65535)][int]$TlsPort = 5101)
$ErrorActionPreference = 'Stop'
$backendRoot = Split-Path $PSScriptRoot -Parent
$envPath = Join-Path $PSScriptRoot '.env'
if (!(Test-Path -LiteralPath $envPath)) { & (Join-Path $PSScriptRoot 'prepare.ps1') }
$settings = @{}
foreach ($line in Get-Content -LiteralPath $envPath) {
    if ($line -match '^([A-Z_]+)=(.*)$') { $settings[$Matches[1]] = $Matches[2] }
}
if ($TlsPort -eq [int]$settings['INTEGRATION_API_PORT'] -or $TlsPort -eq [int]$settings['SWAGGER_PORT']) {
    throw 'TLS, HTTP API and Swagger ports must differ.'
}
$composePath = Join-Path $PSScriptRoot 'compose.yaml'
$composeArgs = @('compose', '--env-file', $envPath, '-f', $composePath)
$tlsDir = Join-Path ([System.IO.Path]::GetTempPath()) ('tmc-api-tls-' + [guid]::NewGuid().ToString('N'))
$saved = @{}
foreach ($key in @('TMC_INTEGRATION_URL', 'SEED_PASSWORD', 'TMC_SWAGGER_ORIGIN', 'TMC_TLS_URL', 'TMC_TEST_TLS_DIR')) {
    $saved[$key] = [Environment]::GetEnvironmentVariable($key, 'Process')
}
$tlsStarted = $false
Push-Location $backendRoot
try {
    go run ./integration/tlsfixture $tlsDir
    if ($LASTEXITCODE -ne 0) { throw 'Failed to generate temporary TLS certificates.' }
    $overlay = @'
services:
  backend-tls:
    extends:
      file: @COMPOSE@
      service: backend
    image: tmc-qr-integration-backend:latest
    ports: !override
      - "127.0.0.1:@PORT@:5000"
    volumes:
      - type: bind
        source: @CERTDIR@
        target: /test-tls
        read_only: true
    environment:
      TLS_CERT_FILE: /test-tls/server.pem
      TLS_KEY_FILE: /test-tls/server-key.pem
      TLS_CLIENT_CA_FILE: /test-tls/ca.pem
'@
    $overlay = $overlay.Replace('@COMPOSE@', ($composePath | ConvertTo-Json -Compress)).Replace('@CERTDIR@', ($tlsDir | ConvertTo-Json -Compress)).Replace('@PORT@', [string]$TlsPort)
    $overlayPath = Join-Path $tlsDir 'compose-tls.yaml'
    [System.IO.File]::WriteAllText($overlayPath, $overlay, [System.Text.UTF8Encoding]::new($false))
    docker @composeArgs up -d --build --wait backend
    if ($LASTEXITCODE -ne 0) { throw 'Failed to start isolated HTTP API/database.' }
    $tlsStarted = $true
    docker @composeArgs -f $overlayPath up -d --no-build --no-deps --wait backend-tls
    if ($LASTEXITCODE -ne 0) { throw 'Failed to start isolated HTTPS API.' }
    $env:TMC_INTEGRATION_URL = "http://127.0.0.1:$($settings['INTEGRATION_API_PORT'])"
    $env:SEED_PASSWORD = $settings['SEED_PASSWORD']
    $env:TMC_SWAGGER_ORIGIN = "http://localhost:$($settings['SWAGGER_PORT'])"
    $env:TMC_TLS_URL = "https://127.0.0.1:$TlsPort"
    $env:TMC_TEST_TLS_DIR = $tlsDir
    go test ./... -count=1 -v
    if ($LASTEXITCODE -ne 0) { throw 'API tests failed; inspect the named failing scenarios above.' }
} finally {
    if ($tlsStarted) {
        docker @composeArgs -f $overlayPath rm -sf backend-tls
        if ($LASTEXITCODE -ne 0) { Write-Warning "TLS container cleanup failed; temporary certificate directory retained: $tlsDir" }
    }
    foreach ($key in $saved.Keys) { [Environment]::SetEnvironmentVariable($key, $saved[$key], 'Process') }
    Pop-Location
    # Delete only the known files created by this invocation, without recursive removal.
    if (!$tlsStarted -or $LASTEXITCODE -eq 0) {
        foreach ($name in @('ca.pem','server.pem','server-key.pem','client.pem','client-key.pem','compose-tls.yaml')) {
            $file = Join-Path $tlsDir $name
            if (Test-Path -LiteralPath $file) { Remove-Item -LiteralPath $file -Force }
        }
        if (Test-Path -LiteralPath $tlsDir) { Remove-Item -LiteralPath $tlsDir }
    }
}
