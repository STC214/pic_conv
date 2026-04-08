param(
    [string]$Output = "dist/PicConv.exe"
)

$ErrorActionPreference = "Stop"

$buildRoot = Get-Location
$distDir = Join-Path $buildRoot "dist"
$env:GOTMPDIR = Join-Path $buildRoot ".gotmp"
$env:GOCACHE = Join-Path $buildRoot ".gocache"
$env:TEMP = $env:GOTMPDIR
$env:TMP = $env:GOTMPDIR

New-Item -ItemType Directory -Force -Path $distDir, $env:GOTMPDIR, $env:GOCACHE | Out-Null

if (-not (Test-Path "01.ico")) {
    throw "Missing icon file: 01.ico"
}

New-Item -ItemType Directory -Force -Path "assets" | Out-Null

function Test-NewerThan {
    param(
        [Parameter(Mandatory = $true)][string]$Source,
        [Parameter(Mandatory = $true)][string]$Target
    )

    if (-not (Test-Path $Target)) {
        return $false
    }

    return ((Get-Item $Target).LastWriteTime -ge (Get-Item $Source).LastWriteTime)
}

if (-not (Test-NewerThan -Source "01.ico" -Target "assets/icon_square.png")) {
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
}

if (-not (Test-NewerThan -Source "assets/icon_square.png" -Target "assets/icon_square.ico")) {
    ffmpeg -y -i assets/icon_square.png assets/icon_square.ico | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "ffmpeg failed while creating assets/icon_square.ico"
    }
}

if (-not (Test-NewerThan -Source "icon_windows.rc" -Target "icon_windows.syso") -or -not (Test-NewerThan -Source "assets/icon_square.ico" -Target "icon_windows.syso")) {
    windres icon_windows.rc -O coff -o icon_windows.syso
    if ($LASTEXITCODE -ne 0) {
        throw "windres failed while creating icon_windows.syso"
    }
}

go build -buildvcs=false -trimpath -ldflags "-H=windowsgui -s -w" -o $Output .
Write-Host "Build complete: $Output"
