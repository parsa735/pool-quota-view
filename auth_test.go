package main

import (
	"net/http"
	"net/url"
	"testing"
)

func TestExtractAPIKeyFromHeaders(t *testing.T) {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer sk-pool")
	key, status, _ := extractAPIKey(headers, nil)
	if status != 0 || key != "sk-pool" {
		t.Fatalf("got key=%q status=%d", key, status)
	}

	headers = http.Header{}
	headers.Set("X-Api-Key", "sk-header")
	key, status, _ = extractAPIKey(headers, nil)
	if status != 0 || key != "sk-header" {
		t.Fatalf("got key=%q status=%d", key, status)
	}
}

func TestExtractAPIKeyRejectsQueryAndMissing(t *testing.T) {
	_, status, _ := extractAPIKey(http.Header{}, url.Values{"key": []string{"sk-pool"}})
	if status != http.StatusBadRequest {
		t.Fatalf("query key status = %d", status)
	}
	_, status, _ = extractAPIKey(http.Header{}, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("missing key status = %d", status)
	}
}

func TestAuthorizePoolKey(t *testing.T) {
	policy, err := parsePolicy([]byte(`bindings: ["sk-a=claude-a*.json"]`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := authorizePoolKey(policy, "sk-a"); !ok {
		t.Fatal("expected bound key to authorize")
	}
	if _, ok := authorizePoolKey(policy, "sk-b"); ok {
		t.Fatal("unknown key authorized")
	}
}
