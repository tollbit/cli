package foundry

import (
	"fmt"
	"strings"
)

// ParsePropertyHost validates and normalizes a property hostname (foundry rules).
func ParsePropertyHost(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("property is required")
	}
	if strings.Contains(raw, "://") {
		return "", fmt.Errorf("property must not include a protocol")
	}
	if strings.ContainsAny(raw, "/?#") {
		return "", fmt.Errorf("property must be a hostname without path or query")
	}
	host := normalizePropertyHost(raw)
	if !isValidPropertyHost(host) {
		return "", fmt.Errorf("property must be a valid hostname")
	}
	return host, nil
}

func normalizePropertyHost(host string) string {
	host = strings.TrimSpace(host)
	host = strings.TrimSuffix(host, ".")
	return strings.ToLower(host)
}

func isValidPropertyHost(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	if strings.Contains(host, " ") {
		return false
	}
	return strings.Contains(host, ".")
}
