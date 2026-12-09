package util

import "regexp"

var redactionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(authorization\s*[:=]\s*bearer\s+)[A-Za-z0-9._~+/=-]+`),
	regexp.MustCompile(`(?i)((?:api[_-]?key|token|secret|password|passwd|pwd|aws_secret_access_key)\s*[:=]\s*)([^\s"']+)`),
	regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
}

// RedactSecrets masks common secret values, tokens, and private key blocks in logs or error messages.
func RedactSecrets(input string) string {
	out := redactionPatterns[0].ReplaceAllString(input, "${1}[REDACTED]")
	out = redactionPatterns[1].ReplaceAllString(out, "${1}[REDACTED]")
	out = redactionPatterns[2].ReplaceAllString(out, "[REDACTED PRIVATE KEY]")
	return out
}
