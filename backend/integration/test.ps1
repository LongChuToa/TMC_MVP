$ErrorActionPreference = 'Stop'
$envPath = Join-Path $PSScriptRoot '.env'
if (!(Test-Path -LiteralPath $envPath)) { throw 'Run integration/prepare.ps1 first.' }
$settings = @{}
foreach ($line in Get-Content -LiteralPath $envPath) {
    if ($line -match '^([A-Z_]+)=(.*)$') { $settings[$Matches[1]] = $Matches[2] }
}
$previousUrl = $env:TMC_INTEGRATION_URL
$previousPassword = $env:SEED_PASSWORD
$previousOrigin = $env:TMC_SWAGGER_ORIGIN
try {
    $env:TMC_INTEGRATION_URL = "http://127.0.0.1:$($settings['INTEGRATION_API_PORT'])"
    $env:SEED_PASSWORD = $settings['SEED_PASSWORD']
    $env:TMC_SWAGGER_ORIGIN = "http://localhost:$($settings['SWAGGER_PORT'])"
    Push-Location (Join-Path $PSScriptRoot '..')
    try {
        go test ./integration/qr -count=1 -v
        if ($LASTEXITCODE -ne 0) { throw 'Integration checks failed.' }
    } finally { Pop-Location }
} finally {
    $env:TMC_INTEGRATION_URL = $previousUrl
    $env:SEED_PASSWORD = $previousPassword
    $env:TMC_SWAGGER_ORIGIN = $previousOrigin
}
