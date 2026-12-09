# Security Model and Threat Boundaries

## Scope and Trust Model

MicroCompute is designed for **personal/trusted-device compute pooling**: a user executing their own commands across machines they already control via SSH.

- **What MicroCompute protects against:**
  - Man-in-the-middle SSH interception (enforces `known_hosts` verification by default via `pkg/sshutil/knownhosts.go`).
  - Accidental secret exfiltration (blocks `.ssh`, `.aws`, `.gnupg`, `.kube`, `.git`, `.env*`, `id_*`, `*.pem`, `*.key`, `*.p12`, `*.pfx` unless `--allow-sensitive` is explicitly passed).
  - Path traversal on staged inputs or retrieved outputs (`internal/util/paths.go` and `internal/transfer/sftp.go` reject `..`, symlink escapes, NUL bytes, and remote symlinks).
  - Shell injection in remote execution (`internal/exec/runner.go` quotes every argument individually via `util.ShellQuote`; local execution invokes `exec.CommandContext` directly without a shell).
  - Duplicate side effects on network failure (local fallback is restricted strictly to pre-execution `connect` and `stage` phases).
  - Secret leakage in logs/errors (`util.RedactSecrets`) and permissive config permissions (`0700` dirs, `0600` files).
- **What MicroCompute does NOT provide:**
  - It is **not** an untrusted multi-tenant sandbox (like gVisor/Firecracker/WASM). A remote user account executes the command with that user's normal non-privileged OS permissions.

## Non-Privileged Execution

MicroCompute never requires `root`, `sudo`, custom kernel modules, or an unauthenticated listening daemon. Standard OpenSSH server + SFTP subsystem under an ordinary user account is sufficient.

## Reporting a Vulnerability

Please open a private security advisory or contact the maintainers directly rather than posting exploit details in a public issue before a fix is available.
