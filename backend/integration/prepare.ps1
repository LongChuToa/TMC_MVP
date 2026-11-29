param(
    [ValidateRange(1024, 65535)][int]$ApiPort = 5100,
    [ValidateRange(1024, 65535)][int]$SwaggerPort = 8080
)
$ErrorActionPreference = 'Stop'
$envPath = Join-Path $PSScriptRoot '.env'
if (Test-Path -LiteralPath $envPath) {
    throw 'integration/.env already exists. Keep it to preserve the database password and encryption keys.'
}
if ($ApiPort -eq $SwaggerPort) { throw 'API and Swagger ports must differ.' }
function New-DevelopmentSecret {
    $bytes = New-Object byte[] 32
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    return [Convert]::ToBase64String($bytes)
}
$content = @(
    "INTEGRATION_API_PORT=$ApiPort"
    "SWAGGER_PORT=$SwaggerPort"
    "INTEGRATION_DB_PASSWORD=$(New-DevelopmentSecret)"
    "JWT_SECRET_KEY=$(New-DevelopmentSecret)"
    "PII_ENCRYPTION_KEY=$(New-DevelopmentSecret)"
    "PII_INDEX_KEY=$(New-DevelopmentSecret)"
    "SEED_PASSWORD=$(New-DevelopmentSecret)"
)
[System.IO.File]::WriteAllLines($envPath, $content, [System.Text.UTF8Encoding]::new($false))
Write-Host 'Created integration/.env with independent development secrets (ignored by git).'
Write-Host "Swagger: http://localhost:$SwaggerPort | API: http://localhost:$ApiPort"
