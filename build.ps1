$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$WebDir = Join-Path $Root "web"
$DistDir = Join-Path $Root "dist"

New-Item -ItemType Directory -Force -Path $DistDir | Out-Null

Write-Host "[1/2] Building Material Design 2 Web UI..."
Push-Location $WebDir
try {
    if (-not (Get-Command bun -ErrorAction SilentlyContinue)) {
        $env:PATH = "$env:LOCALAPPDATA\Microsoft\WinGet\Links;$env:USERPROFILE\.bun\bin;$env:PATH"
    }
    bun run build
} finally {
    Pop-Location
}

Write-Host "[2/2] Compiling laplace-chat-osu.exe..."
Push-Location $Root
try {
    $env:CGO_ENABLED = "0"
    go build -trimpath -ldflags="-s -w" -o (Join-Path $DistDir "laplace-chat-osu.exe") ./cmd/laplace-chat-osu
} finally {
    Pop-Location
}

Write-Host "Build complete:"
Write-Host "  - $(Join-Path $DistDir 'laplace-chat-osu.exe')"
