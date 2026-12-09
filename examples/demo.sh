#!/usr/bin/env bash
set -euo pipefail

go build -ldflags="-s -w" -o microcompute ./cmd/microcompute
export MICROCOMPUTE_HOME="$PWD/.microcompute-demo"

./microcompute init --force
./microcompute doctor
./microcompute benchmark
./microcompute plan --explain -- echo "dry-run placement"
./microcompute run --explain -- echo "executed via MicroCompute"
./microcompute stats

# Run automated multi-device offload vs slow-link local counterexample test:
go test -v -run TestReproduciblePlacementScenarios ./internal/orchestrator
