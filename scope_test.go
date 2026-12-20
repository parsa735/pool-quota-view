package main

import "testing"

func TestFilterPoolAccounts(t *testing.T) {
	policy, err := parsePolicy([]byte(`bindings: ["sk-a=claude-a*.json"]`))
	if err != nil {
		t.Fatal(err)
	}
	files := []authFile{
		{ID: "claude-a1.json", Name: "claude-a1.json"},
		{ID: "claude-b1.json", Name: "claude-b1.json"},
		{ID: "other", Name: "claude-a2.json"},
	}
	got := filterPoolAccounts(files, policy.bindingFor("sk-a"))
	if len(got) != 2 {
		t.Fatalf("got %d accounts: %+v", len(got), got)
	}
}

func TestIsClaudeAccount(t *testing.T) {
	if !isClaudeAccount(authFile{Type: "claude"}) {
		t.Fatal("type claude not detected")
	}
	if isClaudeAccount(authFile{Type: "codex", Name: "codex-a.json"}) {
		t.Fatal("codex detected as claude")
	}
}
