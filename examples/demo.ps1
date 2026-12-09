# Reproducible MicroCompute demo (Windows PowerShell)
$ErrorActionPreference = "Stop"

go build -ldflags="-s -w" -o microcompute.exe ./cmd/microcompute
$env:MICROCOMPUTE_HOME = Join-Path $PWD ".microcompute-demo"

./microcompute.exe init --force
./microcompute.exe doctor
./microcompute.exe benchmark
./microcompute.exe plan --explain -- cmd /C echo "dry-run placement"
./microcompute.exe run --explain -- cmd /C echo "executed via MicroCompute"
./microcompute.exe stats

# Run automated multi-device offload vs slow-link local counterexample test:
go test -v -run TestReproduciblePlacementScenarios ./internal/orchestrator
