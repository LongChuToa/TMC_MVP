$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$publicRoot = Join-Path (Split-Path $PSScriptRoot -Parent) 'public'
New-Item -ItemType Directory -Path (Join-Path $publicRoot 'icons') -Force | Out-Null
$svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512"><rect width="512" height="512" fill="#0f172a"/><rect x="56" y="56" width="400" height="400" rx="64" fill="none" stroke="#2563eb" stroke-width="16"/><text x="256" y="272" text-anchor="middle" dominant-baseline="middle" font-family="Arial,sans-serif" font-size="132" font-weight="700" fill="white">TMC</text></svg>'
[System.IO.File]::WriteAllText((Join-Path $publicRoot 'favicon.svg'), $svg, [System.Text.UTF8Encoding]::new($false))
foreach ($size in @(180,192,512)) {
    $bitmap = New-Object System.Drawing.Bitmap($size, $size)
    $graphics = [System.Drawing.Graphics]::FromImage($bitmap)
    $font = New-Object System.Drawing.Font('Arial', ($size * 0.255), [System.Drawing.FontStyle]::Bold, [System.Drawing.GraphicsUnit]::Pixel)
    $format = New-Object System.Drawing.StringFormat
    $format.Alignment = [System.Drawing.StringAlignment]::Center
    $format.LineAlignment = [System.Drawing.StringAlignment]::Center
    try {
        $graphics.Clear([System.Drawing.ColorTranslator]::FromHtml('#0f172a'))
        $graphics.TextRenderingHint = [System.Drawing.Text.TextRenderingHint]::AntiAliasGridFit
        $graphics.DrawString('TMC', $font, [System.Drawing.Brushes]::White, [System.Drawing.RectangleF]::new(0,0,$size,$size), $format)
        $bitmap.Save((Join-Path $publicRoot ('icons/pwa-' + $size + '.png')), [System.Drawing.Imaging.ImageFormat]::Png)
    } finally { $format.Dispose(); $font.Dispose(); $graphics.Dispose(); $bitmap.Dispose() }
}
