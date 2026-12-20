package main

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
)

var queryKeyNames = []string{"key", "api_key", "api-key"}

func extractAPIKey(headers http.Header, query url.Values) (string, int, string) {
	if hasQueryAPIKey(query) {
		return "", http.StatusBadRequest, "API keys must be sent in the Authorization or X-Api-Key header"
	}
	if headers == nil {
		return "", http.StatusUnauthorized, "missing API key"
	}
	if key := bearerToken(headers.Get("Authorization")); key != "" {
		return key, 0, ""
	}
	if key := strings.TrimSpace(headers.Get("X-Api-Key")); key != "" {
		return key, 0, ""
	}
	return "", http.StatusUnauthorized, "missing API key"
}

func hasQueryAPIKey(query url.Values) bool {
	if query == nil {
		return false
	}
	for _, name := range queryKeyNames {
		if strings.TrimSpace(query.Get(name)) != "" {
			return true
		}
	}
	return false
}

func bearerToken(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}
	const prefix = "bearer "
	if len(header) >= len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
		return strings.TrimSpace(header[len(prefix):])
	}
	return ""
}

func authorizePoolKey(p *policy, presented string) (*binding, bool) {
	if p == nil {
		return nil, false
	}
	presented = strings.TrimSpace(presented)
	if presented == "" {
		return nil, false
	}
	matched := p.bindingFor(presented)
	if matched == nil {
		return nil, false
	}
	for configured := range p.byKey {
		if subtle.ConstantTimeCompare([]byte(configured), []byte(strings.ToLower(presented))) == 1 {
			return matched, true
		}
	}
	return nil, false
}
