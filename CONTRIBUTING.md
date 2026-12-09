# Contributing to MicroCompute

Contributions are welcome! Please keep changes focused, well-tested, and faithful to MicroCompute's minimalism and security standards.

## Development Workflow

```bash
go fmt ./...
go vet ./...
go test -count=1 ./...
go build ./cmd/microcompute
```

## Guidelines

- Keep `internal/scheduler` pure and independently testable (no network or disk I/O inside `Decide`).
- Never bypass SSH host-key checks or weaken path-traversal protections in tests or production code.
- Preserve upstream MIT/BSD copyright notices in `LICENSE` and `THIRD_PARTY_NOTICES.md`.
- Do not fabricate benchmark results or claim platform verification that was not executed.
