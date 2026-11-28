package cli

import (
	"path"
	"strings"
)

// secretPatterns are $HOME-relative paths (full path with "/", otherwise a
// base name) that adopt refuses without --force. DESIGN.md: Safety 7.
var secretPatterns = []string{
	".ssh/id_*", // private keys; public keys (*.pub) are allowed below
	"*.pem", "*.key", "*.p12", "*.pfx",
	".env", ".env.*",
	".netrc", ".pgpass", ".git-credentials",
	".aws/credentials", ".docker/config.json", ".kube/config",
	".gnupg/*",
}

// looksSecret reports whether rel matches a secret pattern, and which one.
func looksSecret(rel string) (string, bool) {
	base := path.Base(rel)
	for _, pat := range secretPatterns {
		name := base
		if strings.Contains(pat, "/") {
			name = rel
			if strings.HasSuffix(pat, "/*") && strings.HasPrefix(rel, strings.TrimSuffix(pat, "*")) {
				return pat, true // anything under the directory
			}
		}
		if ok, _ := path.Match(pat, name); ok {
			if pat == ".ssh/id_*" && strings.HasSuffix(rel, ".pub") {
				continue
			}
			return pat, true
		}
	}
	return "", false
}
