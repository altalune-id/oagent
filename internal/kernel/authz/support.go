package authz

import (
	"strings"

	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/scope"
)

// SupportScopes returns what a support session of mode holds: every read scope, the only mode at launch.
func SupportScopes(_ session.SupportMode) []string {
	var out []string
	for _, n := range scope.Names() {
		if strings.HasSuffix(n, ":read") {
			out = append(out, n)
		}
	}
	return out
}
