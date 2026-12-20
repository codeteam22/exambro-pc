# Build Ujian Online PC untuk Windows dari PowerShell.
#   .\build.ps1                         → versi 0.0.0-dev (tanpa pembaruan otomatis)
#   .\build.ps1 -Versi 1.2.0                 (repo bawaan: codeteam22/exambro-pc)
# Env opsional: $env:KUNCI_SEGEL (harus SAMA di semua rilis, lihat README).
param(
    [string]$Versi = "0.0.0-dev",
    [string]$Repo = ""
)
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

$Versi = $Versi.TrimStart("v")
$angka = ($Versi -split "-")[0]
$mod = "github.com/codeteam22/exambro-pc/internal/versi"
$waktu = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$ld = "-s -w -H windowsgui -X $mod.Versi=$Versi -X $mod.Dibangun=$waktu"
if ($Repo) { $ld += " -X $mod.Repo=$Repo" }  # kosong = repo bawaan di internal/versi/versi.go
# Kunci segel rilis: env KUNCI_SEGEL, atau berkas rahasia di luar repo.
$berkasSegel = Join-Path $PSScriptRoot "..\exambro-pc-RAHASIA\kunci-segel.txt"
if (-not $env:KUNCI_SEGEL -and (Test-Path $berkasSegel)) { $env:KUNCI_SEGEL = (Get-Content $berkasSegel -Raw).Trim() }
if ($env:KUNCI_SEGEL) { $ld += " -X $mod.KunciSegel=$($env:KUNCI_SEGEL)" }

New-Item -ItemType Directory -Force dist | Out-Null
go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch amd64,386 --product-version "$angka.0" --file-version "$angka.0"
if ($LASTEXITCODE -ne 0) { throw "go-winres gagal" }

foreach ($arch in @("amd64", "386")) {
    Write-Host "-> windows/$arch"
    $env:CGO_ENABLED = "0"; $env:GOOS = "windows"; $env:GOARCH = $arch
    go build -trimpath -ldflags $ld -o "dist/UjianOnline_windows_$arch.exe" .
    if ($LASTEXITCODE -ne 0) { throw "build $arch gagal" }
}
Remove-Item env:GOOS, env:GOARCH, env:CGO_ENABLED -ErrorAction SilentlyContinue
Remove-Item rsrc_windows_*.syso -ErrorAction SilentlyContinue
Get-ChildItem dist | Format-Table Name, Length
