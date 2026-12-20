package main

import "testing"

func TestParseCompactAndObjectBindings(t *testing.T) {
	policy, err := parsePolicy([]byte(`
bindings:
  - "sk-front=claude-front-*.json,claude-shared.json"
  - key: sk-content
    allow: ["claude-content-*"]
refresh_min_interval_seconds: 15
`))
	if err != nil {
		t.Fatal(err)
	}
	if policy.refreshIntervalSeconds != 15 {
		t.Fatalf("interval = %d", policy.refreshIntervalSeconds)
	}
	front := policy.bindingFor("SK-FRONT")
	if front == nil || !front.matches("claude-front-a.json") || !front.matches("claude-shared.json") {
		t.Fatalf("frontend binding mismatch: %+v", front)
	}
	if front.matches("claude-content-a.json") {
		t.Fatal("frontend key matched content account")
	}
	content := policy.bindingFor("sk-content")
	if content == nil || !content.matches("claude-content-b") {
		t.Fatal("content binding mismatch")
	}
}

func TestParsePolicyRejectsInvalidConfig(t *testing.T) {
	cases := []string{
		`bindings: ["missing-equals"]`,
		`bindings: ["sk-a="]`,
		"bindings:\n  - key: sk-a\n    allow: ['[']",
		"bindings:\n  - sk-a=one.json\n  - sk-a=two.json",
		"refresh_min_interval_seconds: 2",
	}
	for _, raw := range cases {
		if _, err := parsePolicy([]byte(raw)); err == nil {
			t.Fatalf("expected error for %q", raw)
		}
	}
}

func TestParsePolicyDefaultInterval(t *testing.T) {
	policy, err := parsePolicy([]byte(`bindings: ["sk-a=claude-*.json"]`))
	if err != nil {
		t.Fatal(err)
	}
	if policy.refreshIntervalSeconds != defaultRefreshIntervalSeconds {
		t.Fatalf("interval = %d", policy.refreshIntervalSeconds)
	}
}
