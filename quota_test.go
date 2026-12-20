package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type fakeHost struct {
	files       []authFile
	creds       map[string]json.RawMessage
	httpCalls   int
	usageBody   []byte
	profileBody []byte
}

func (f *fakeHost) AuthList(string) ([]authFile, error) { return f.files, nil }

func (f *fakeHost) AuthGet(_ string, authIndex string) (json.RawMessage, error) {
	return f.creds[authIndex], nil
}

func (f *fakeHost) HTTPDo(_ string, _ string, rawURL string, headers http.Header) (int, []byte, error) {
	f.httpCalls++
	if !strings.Contains(headers.Get("Authorization"), "token-") {
		return 401, []byte(`{"error":"missing token"}`), nil
	}
	if strings.Contains(rawURL, "/usage") {
		return 200, f.usageBody, nil
	}
	return 200, f.profileBody, nil
}

func TestQuotaIsolationSanitizationAndCache(t *testing.T) {
	yaml := `
bindings:
  - "sk-front=claude-front-*.json"
  - "sk-content=claude-content-*.json"
refresh_min_interval_seconds: 30
`
	if err := configureForTest(yaml); err != nil {
		t.Fatal(err)
	}
	host := &fakeHost{
		files: []authFile{
			{ID: "claude-front-1.json", Name: "claude-front-1.json", AuthIndex: "idx-front", Type: "claude"},
			{ID: "claude-content-1.json", Name: "claude-content-1.json", AuthIndex: "idx-content", Type: "claude"},
		},
		creds: map[string]json.RawMessage{
			"idx-front":   json.RawMessage(`{"type":"claude","access_token":"token-front","refresh_token":"refresh-front"}`),
			"idx-content": json.RawMessage(`{"type":"claude","access_token":"token-content","refresh_token":"refresh-content"}`),
		},
		usageBody:   []byte(`{"five_hour":{"utilization":10,"resets_at":"2026-12-20T20:00:00Z"},"seven_day":{"utilization":20,"resets_at":"2026-12-25T00:00:00Z"}}`),
		profileBody: []byte(`{"account":{"has_claude_pro":true,"has_claude_max":false}}`),
	}
	activeHost = host

	front := serveQuota(managementRequest{
		Path:    "/v0/resource/plugins/pool-quota-view/quota",
		Headers: http.Header{"Authorization": []string{"Bearer sk-front"}},
	})
	if front.StatusCode != http.StatusOK {
		t.Fatalf("front status = %d body=%s", front.StatusCode, front.Body)
	}
	body := string(front.Body)
	if !strings.Contains(body, "claude-front-1.json") || strings.Contains(body, "claude-content-1.json") {
		t.Fatalf("front body leaked or missed accounts: %s", body)
	}
	for _, secret := range []string{"token-front", "refresh-front", "token-content", "refresh-content"} {
		if strings.Contains(body, secret) {
			t.Fatalf("response leaked %s: %s", secret, body)
		}
	}

	content := serveQuota(managementRequest{
		Path:    "/v0/resource/plugins/pool-quota-view/quota",
		Headers: http.Header{"Authorization": []string{"Bearer sk-content"}},
	})
	if !strings.Contains(string(content.Body), "claude-content-1.json") || strings.Contains(string(content.Body), "claude-front-1.json") {
		t.Fatalf("content body = %s", content.Body)
	}

	callsAfterFirst := host.httpCalls
	cached := serveQuota(managementRequest{
		Path:    "/v0/resource/plugins/pool-quota-view/quota",
		Headers: http.Header{"Authorization": []string{"Bearer sk-front"}},
	})
	if host.httpCalls != callsAfterFirst {
		t.Fatalf("cached refresh made extra HTTP calls: %d -> %d", callsAfterFirst, host.httpCalls)
	}
	if !strings.Contains(string(cached.Body), `"cached":true`) {
		t.Fatalf("expected cached response, got %s", cached.Body)
	}

	unknown := serveQuota(managementRequest{
		Headers: http.Header{"Authorization": []string{"Bearer sk-unknown"}},
	})
	if unknown.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unknown status = %d", unknown.StatusCode)
	}
}

func configureForTest(yaml string) error {
	policy, err := parsePolicy([]byte(yaml))
	if err != nil {
		return err
	}
	runtimeState.Store(&pluginRuntime{policy: policy, cache: newQuotaCache()})
	return nil
}
