// auth.go provides helpers for extracting authentication credentials from
// incoming HTTP requests.
//
// WASAText uses Bearer Authentication: after login the client receives a user
// ID (UUID) and must include it in every subsequent request as:
//
//	Authorization: Bearer <userID>
//
// This is a simplified scheme suitable for the course project; in production
// the token would be a signed JWT issued by an identity provider.
package api

import (
	"net/http"
	"strings"
)

// extractBearerToken parses the Authorization header and returns the Bearer
// token value (i.e. the user ID). Returns an empty string if the header is
// absent or malformed, which callers treat as "unauthenticated".
func extractBearerToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return ""
	}
	// Expected format: "Bearer <token>"
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
