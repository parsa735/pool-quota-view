package main

import "testing"

func TestParseClaudeUsageAndPlan(t *testing.T) {
	view, err := parseClaudeUsage([]byte(`{
		"five_hour": {"utilization": 100, "resets_at": "2026-12-20T20:00:00Z"},
		"seven_day": {"utilization": 20, "resets_at": "2026-12-25T00:00:00Z"},
		"extra_usage": {"is_enabled": false, "monthly_limit": 5000, "used_credits": 0, "currency": "USD"}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Windows) != 2 {
		t.Fatalf("windows = %+v", view.Windows)
	}
	if view.Windows[0].RemainingPercent == nil || *view.Windows[0].RemainingPercent != 0 {
		t.Fatalf("five hour remaining = %+v", view.Windows[0].RemainingPercent)
	}
	if view.Windows[1].RemainingPercent == nil || *view.Windows[1].RemainingPercent != 80 {
		t.Fatalf("weekly remaining = %+v", view.Windows[1].RemainingPercent)
	}
	if view.ExtraUsage == nil || view.ExtraUsage.Enabled == nil || *view.ExtraUsage.Enabled {
		t.Fatalf("extra usage = %+v", view.ExtraUsage)
	}
	if plan := parseClaudePlanType([]byte(`{"account":{"has_claude_pro":true,"has_claude_max":false}}`)); plan != "Pro" {
		t.Fatalf("plan = %q", plan)
	}
}

func TestExtractAccessTokenNested(t *testing.T) {
	token := extractAccessToken([]byte(`{"type":"claude","metadata":{"access_token":"secret-token"}}`))
	if token != "secret-token" {
		t.Fatalf("token = %q", token)
	}
}
