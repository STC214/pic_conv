param(
    [string]$Output = "pic_conv.exe"
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path "01.ico")) {
    throw "Missing icon file: 01.ico"
}

New-Item -ItemType Directory -Force -Path "assets" | Out-Null

$size = ffprobe -v error -show_entries stream=width,height -of default=noprint_wrappers=1:nokey=1 01.ico
if ($LASTEXITCODE -ne 0 -or $size.Count -lt 2) {
    throw "ffprobe failed to read icon size from 01.ico"
}
$w = [int]$size[0]
$h = [int]$size[1]
$side = [Math]::Min($w, $h)
$x = [Math]::Floor(($w - $side) / 2)

# Keep the top part and crop to a square icon.
ffmpeg -y -i 01.ico -vf "crop=$side`:$side`:$x`:0" -frames 1 -update 1 assets/icon_square.png | Out-Null
if ($LASTEXITCODE -ne 0) {
    throw "ffmpeg failed while creating assets/icon_square.png"
}

ffmpeg -y -i assets/icon_square.png assets/icon_square.ico | Out-Null
if ($LASTEXITCODE -ne 0) {
    throw "ffmpeg failed while creating assets/icon_square.ico"
}

windres icon_windows.rc -O coff -o icon_windows.syso
if ($LASTEXITCODE -ne 0) {
    throw "windres failed while creating icon_windows.syso"
}

go build -trimpath -ldflags "-H=windowsgui -s -w" -o $Output .
Write-Host "Build complete: $Output"
