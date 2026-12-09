param(
    [string]$Version = "0.1.0",
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64"
)
$ErrorActionPreference = "Stop"

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = $Arch

New-Item -ItemType Directory -Force -Path "dist" | Out-Null
$payloadPath = "cmd/microcompute-setup/payload/microcompute.exe"

go build -ldflags="-s -w -X main.version=$Version" -o $payloadPath ./cmd/microcompute
go build -tags embed_payload -ldflags="-s -w -H windowsgui -X main.version=$Version" -o "dist/microcompute-setup-$Arch.exe" ./cmd/microcompute-setup
Remove-Item $payloadPath -Force

Write-Output "Built dist/microcompute-setup-$Arch.exe"
