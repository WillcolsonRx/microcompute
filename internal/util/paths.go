package util

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var validIDRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

// ValidateDeviceName checks that a registered device name is safe for config keys,
// CLI arguments, and remote lock/directory paths.
func ValidateDeviceName(name string) error {
	if !validIDRe.MatchString(name) {
		return fmt.Errorf("invalid device name %q: must match ^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$", name)
	}
	if name == "local" || name == "all" {
		return fmt.Errorf("device name %q is reserved", name)
	}
	return nil
}

// ValidateDeclaredPath ensures a user-declared input or output path stays strictly
// within baseDir (no path traversal via '..' or absolute paths escaping baseDir).
// Returns the resolved local absolute path and normalized POSIX relative path
// suitable for remote staging inside an isolated job directory.
func ValidateDeclaredPath(baseDir, declared string) (localAbs string, relPOSIX string, err error) {
	if declared == "" {
		return "", "", fmt.Errorf("path cannot be empty")
	}
	if strings.ContainsRune(declared, '\x00') {
		return "", "", fmt.Errorf("path contains null byte")
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve base directory: %w", err)
	}
	absBase = filepath.Clean(absBase)

	var candidate string
	if filepath.IsAbs(declared) {
		candidate = filepath.Clean(declared)
	} else {
		candidate = filepath.Clean(filepath.Join(absBase, declared))
	}

	rel, err := filepath.Rel(absBase, candidate)
	if err != nil {
		return "", "", fmt.Errorf("compute relative path for %q: %w", declared, err)
	}
	if rel == "." {
		return "", "", fmt.Errorf("path %q refers to the workspace root itself; declare specific files or subdirectories", declared)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", "", fmt.Errorf("path %q escapes workspace directory %q", declared, absBase)
	}

	// Reject symlinks escaping baseDir when the path already exists.
	if evalBase, err := filepath.EvalSymlinks(absBase); err == nil {
		if evalCand, err := filepath.EvalSymlinks(candidate); err == nil {
			evalRel, err := filepath.Rel(evalBase, evalCand)
			if err != nil || evalRel == ".." || strings.HasPrefix(evalRel, ".."+string(filepath.Separator)) {
				return "", "", fmt.Errorf("symlink %q resolves outside workspace directory", declared)
			}
		}
	}

	posix := filepath.ToSlash(rel)
	cleanedPOSIX := path.Clean(posix)
	if cleanedPOSIX == "." || cleanedPOSIX == ".." || strings.HasPrefix(cleanedPOSIX, "../") || strings.HasPrefix(cleanedPOSIX, "/") {
		return "", "", fmt.Errorf("invalid normalized relative path %q", cleanedPOSIX)
	}

	return candidate, cleanedPOSIX, nil
}

// ValidateRemoteRelativePath validates a relative POSIX path used inside an isolated
// remote job working directory.
func ValidateRemoteRelativePath(relPOSIX string) (string, error) {
	if relPOSIX == "" || strings.ContainsRune(relPOSIX, '\x00') {
		return "", fmt.Errorf("invalid remote relative path")
	}
	if strings.HasPrefix(relPOSIX, "/") || strings.Contains(relPOSIX, "\\") {
		return "", fmt.Errorf("remote relative path %q must be relative POSIX", relPOSIX)
	}
	cleaned := path.Clean(relPOSIX)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("remote relative path %q escapes job directory", relPOSIX)
	}
	return cleaned, nil
}

// IsSensitivePath checks whether a path points to common credential, key, or secret files
// that should not be transferred remotely without explicit user consent.
func IsSensitivePath(relOrAbs string) (bool, string) {
	norm := strings.ToLower(filepath.ToSlash(relOrAbs))
	base := path.Base(norm)
	parts := strings.Split(norm, "/")

	sensitiveDirs := map[string]string{
		".ssh":   "SSH configuration/keys directory",
		".gnupg": "GPG keyring directory",
		".aws":   "AWS credentials directory",
		".kube":  "Kubernetes configuration directory",
		".git":   "Git repository internals",
	}
	for _, seg := range parts {
		if reason, ok := sensitiveDirs[seg]; ok {
			return true, reason
		}
	}

	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true, "environment secrets file"
	}
	if strings.HasPrefix(base, "id_rsa") || strings.HasPrefix(base, "id_ed25519") || strings.HasPrefix(base, "id_ecdsa") {
		return true, "SSH private key"
	}
	for _, ext := range []string{".pem", ".key", ".p12", ".pfx", ".kdbx"} {
		if strings.HasSuffix(base, ext) {
			return true, "cryptographic key or secret store (" + ext + ")"
		}
	}
	if strings.Contains(base, "credentials") || strings.Contains(base, "secret") {
		return true, "file name suggests credentials or secrets"
	}
	return false, ""
}
