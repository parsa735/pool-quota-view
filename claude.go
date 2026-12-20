package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	claudeUsageURL   = "https://api.anthropic.com/api/oauth/usage"
	claudeProfileURL = "https://api.anthropic.com/api/oauth/profile"
	claudeUserAgent  = "claude-cli/2.1.280 (external, cli)"
	claudeBeta       = "oauth-2025-04-20"
)

type quotaWindow struct {
	ID               string   `json:"id"`
	Label            string   `json:"label"`
	UsedPercent      *float64 `json:"used_percent"`
	RemainingPercent *float64 `json:"remaining_percent"`
	ResetsAt         string   `json:"resets_at,omitempty"`
	PeriodHours      int      `json:"period_hours"`
}

type extraUsageView struct {
	Enabled           *bool    `json:"enabled"`
	MonthlyLimit      *float64 `json:"monthly_limit"`
	UsedCredits       *float64 `json:"used_credits"`
	Utilization       *float64 `json:"utilization"`
	Currency          string   `json:"currency,omitempty"`
	DisabledReason    string   `json:"disabled_reason,omitempty"`
	UserDisabled      *bool    `json:"user_disabled"`
	SpendLimitReached *bool    `json:"spend_limit_reached"`
}

type claudeQuotaView struct {
	PlanType   string          `json:"plan_type,omitempty"`
	Windows    []quotaWindow   `json:"windows"`
	ExtraUsage *extraUsageView `json:"extra_usage,omitempty"`
	ObservedAt string          `json:"observed_at,omitempty"`
}

type claudeUsageWindow struct {
	Utilization *float64 `json:"utilization"`
	ResetsAt    *string  `json:"resets_at"`
}

type claudeUsageLimit struct {
	Kind     *string  `json:"kind"`
	Percent  *float64 `json:"percent"`
	ResetsAt *string  `json:"resets_at"`
	IsActive *bool    `json:"is_active"`
	Scope    *struct {
		Model *struct {
			DisplayName *string `json:"display_name"`
		} `json:"model"`
	} `json:"scope"`
}

type claudeUsagePayload struct {
	FiveHour          *claudeUsageWindow  `json:"five_hour"`
	SevenDay          *claudeUsageWindow  `json:"seven_day"`
	SevenDayOAuthApps *claudeUsageWindow  `json:"seven_day_oauth_apps"`
	SevenDayOpus      *claudeUsageWindow  `json:"seven_day_opus"`
	SevenDaySonnet    *claudeUsageWindow  `json:"seven_day_sonnet"`
	SevenDayCowork    *claudeUsageWindow  `json:"seven_day_cowork"`
	IguanaNecktie     *claudeUsageWindow  `json:"iguana_necktie"`
	Limits            []claudeUsageLimit  `json:"limits"`
	ExtraUsage        *claudeExtraPayload `json:"extra_usage"`
}

type claudeExtraPayload struct {
	IsEnabled         *bool    `json:"is_enabled"`
	MonthlyLimit      *float64 `json:"monthly_limit"`
	UsedCredits       *float64 `json:"used_credits"`
	Utilization       *float64 `json:"utilization"`
	Currency          *string  `json:"currency"`
	DisabledReason    *string  `json:"disabled_reason"`
	UserDisabled      *bool    `json:"user_disabled"`
	SpendLimitReached *bool    `json:"spend_limit_reached"`
}

type claudeProfilePayload struct {
	Account *struct {
		HasClaudeMax *bool `json:"has_claude_max"`
		HasClaudePro *bool `json:"has_claude_pro"`
	} `json:"account"`
	Organization *struct {
		OrganizationType   *string `json:"organization_type"`
		SubscriptionStatus *string `json:"subscription_status"`
		RateLimitTier      *string `json:"rate_limit_tier"`
	} `json:"organization"`
}

var claudeWindowDefs = []struct {
	id          string
	label       string
	periodHours int
	pick        func(claudeUsagePayload) *claudeUsageWindow
}{
	{"five-hour", "5-hour limit", 5, func(p claudeUsagePayload) *claudeUsageWindow { return p.FiveHour }},
	{"seven-day", "Weekly limit", 168, func(p claudeUsagePayload) *claudeUsageWindow { return p.SevenDay }},
	{"seven-day-oauth-apps", "Weekly OAuth apps", 168, func(p claudeUsagePayload) *claudeUsageWindow { return p.SevenDayOAuthApps }},
	{"seven-day-opus", "Weekly Opus", 168, func(p claudeUsagePayload) *claudeUsageWindow { return p.SevenDayOpus }},
	{"seven-day-sonnet", "Weekly Sonnet", 168, func(p claudeUsagePayload) *claudeUsageWindow { return p.SevenDaySonnet }},
	{"seven-day-cowork", "Weekly Cowork", 168, func(p claudeUsagePayload) *claudeUsageWindow { return p.SevenDayCowork }},
	{"seven-day-fable", "Weekly Fable", 168, func(p claudeUsagePayload) *claudeUsageWindow { return p.IguanaNecktie }},
}

func fetchClaudeQuota(host hostClient, callbackID, accessToken string) (claudeQuotaView, error) {
	headers := claudeHeaders(accessToken)
	usageStatus, usageBody, err := host.HTTPDo(callbackID, http.MethodGet, claudeUsageURL, headers)
	if err != nil {
		return claudeQuotaView{}, err
	}
	if usageStatus < 200 || usageStatus >= 300 {
		return claudeQuotaView{}, fmt.Errorf("claude usage request failed with status %d", usageStatus)
	}
	view, err := parseClaudeUsage(usageBody)
	if err != nil {
		return claudeQuotaView{}, err
	}
	profileStatus, profileBody, profileErr := host.HTTPDo(callbackID, http.MethodGet, claudeProfileURL, headers)
	if profileErr == nil && profileStatus >= 200 && profileStatus < 300 {
		view.PlanType = parseClaudePlanType(profileBody)
	}
	view.ObservedAt = time.Now().UTC().Format(time.RFC3339)
	return view, nil
}

func claudeHeaders(accessToken string) http.Header {
	return http.Header{
		"Authorization":  []string{"Bearer " + accessToken},
		"Accept":         []string{"application/json"},
		"Content-Type":   []string{"application/json"},
		"User-Agent":     []string{claudeUserAgent},
		"anthropic-beta": []string{claudeBeta},
	}
}

func parseClaudeUsage(raw []byte) (claudeQuotaView, error) {
	var payload claudeUsagePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return claudeQuotaView{}, fmt.Errorf("decode claude usage: %w", err)
	}
	view := claudeQuotaView{Windows: make([]quotaWindow, 0)}
	fable := findFableLimit(payload.Limits)
	for _, def := range claudeWindowDefs {
		window := def.pick(payload)
		if def.id == "seven-day-fable" && fable != nil {
			continue
		}
		if window == nil || window.Utilization == nil {
			continue
		}
		view.Windows = append(view.Windows, buildWindow(def.id, def.label, def.periodHours, window.Utilization, window.ResetsAt))
	}
	if fable != nil && fable.Percent != nil {
		view.Windows = append(view.Windows, buildWindow("seven-day-fable", "Weekly Fable", 168, fable.Percent, fable.ResetsAt))
	}
	if payload.ExtraUsage != nil {
		view.ExtraUsage = &extraUsageView{
			Enabled:           payload.ExtraUsage.IsEnabled,
			MonthlyLimit:      payload.ExtraUsage.MonthlyLimit,
			UsedCredits:       payload.ExtraUsage.UsedCredits,
			Utilization:       payload.ExtraUsage.Utilization,
			Currency:          stringValue(payload.ExtraUsage.Currency),
			DisabledReason:    stringValue(payload.ExtraUsage.DisabledReason),
			UserDisabled:      payload.ExtraUsage.UserDisabled,
			SpendLimitReached: payload.ExtraUsage.SpendLimitReached,
		}
	}
	if len(view.Windows) == 0 && view.ExtraUsage == nil {
		return claudeQuotaView{}, fmt.Errorf("claude usage payload had no quota windows")
	}
	return view, nil
}

func buildWindow(id, label string, periodHours int, used *float64, resetsAt *string) quotaWindow {
	window := quotaWindow{ID: id, Label: label, UsedPercent: used, PeriodHours: periodHours}
	if used != nil {
		remaining := 100 - *used
		if remaining < 0 {
			remaining = 0
		}
		if remaining > 100 {
			remaining = 100
		}
		window.RemainingPercent = &remaining
	}
	if resetsAt != nil {
		window.ResetsAt = strings.TrimSpace(*resetsAt)
	}
	return window
}

func findFableLimit(limits []claudeUsageLimit) *claudeUsageLimit {
	var fallback *claudeUsageLimit
	for i := range limits {
		limit := &limits[i]
		kind := strings.ToLower(strings.TrimSpace(stringValue(limit.Kind)))
		model := ""
		if limit.Scope != nil && limit.Scope.Model != nil {
			model = strings.ToLower(strings.TrimSpace(stringValue(limit.Scope.Model.DisplayName)))
		}
		if kind != "weekly_scoped" || (model != "fable" && model != "fable 5") || limit.Percent == nil {
			continue
		}
		if limit.IsActive != nil && *limit.IsActive {
			return limit
		}
		if fallback == nil {
			fallback = limit
		}
	}
	return fallback
}

func parseClaudePlanType(raw []byte) string {
	var profile claudeProfilePayload
	if err := json.Unmarshal(raw, &profile); err != nil {
		return ""
	}
	if profile.Organization != nil {
		orgType := strings.ToLower(strings.TrimSpace(stringValue(profile.Organization.OrganizationType)))
		status := strings.ToLower(strings.TrimSpace(stringValue(profile.Organization.SubscriptionStatus)))
		if orgType == "claude_team" && status == "active" {
			return "Team"
		}
		tier := strings.ToLower(strings.TrimSpace(stringValue(profile.Organization.RateLimitTier)))
		if strings.HasSuffix(tier, "claude_max_20x") {
			return "Max 20x"
		}
		if strings.HasSuffix(tier, "claude_max_5x") {
			return "Max 5x"
		}
	}
	if profile.Account != nil {
		if profile.Account.HasClaudeMax != nil && *profile.Account.HasClaudeMax {
			return "Max"
		}
		if profile.Account.HasClaudePro != nil && *profile.Account.HasClaudePro {
			return "Pro"
		}
		if profile.Account.HasClaudeMax != nil && profile.Account.HasClaudePro != nil &&
			!*profile.Account.HasClaudeMax && !*profile.Account.HasClaudePro {
			return "Free"
		}
	}
	return ""
}

func extractAccessToken(raw json.RawMessage) string {
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return ""
	}
	return findAccessToken(decoded)
}

func findAccessToken(value any) string {
	switch typed := value.(type) {
	case map[string]any:
		for _, key := range []string{"access_token", "accessToken", "AccessToken"} {
			if token, ok := typed[key].(string); ok && strings.TrimSpace(token) != "" {
				return strings.TrimSpace(token)
			}
		}
		for _, nestedKey := range []string{"token", "tokens", "metadata", "claude", "oauth"} {
			if nested, ok := typed[nestedKey]; ok {
				if token := findAccessToken(nested); token != "" {
					return token
				}
			}
		}
	}
	return ""
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
