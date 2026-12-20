package main

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

type quotaResponse struct {
	Accounts          []accountQuota `json:"accounts"`
	Cached            bool           `json:"cached"`
	RetryAfterSeconds int            `json:"retry_after_seconds"`
	ObservedAt        string         `json:"observed_at,omitempty"`
}

type accountQuota struct {
	Name        string          `json:"name"`
	Type        string          `json:"type"`
	PlanType    string          `json:"plan_type,omitempty"`
	Disabled    bool            `json:"disabled,omitempty"`
	Unavailable bool            `json:"unavailable,omitempty"`
	Status      string          `json:"status"`
	Error       string          `json:"error,omitempty"`
	Windows     []quotaWindow   `json:"windows,omitempty"`
	ExtraUsage  *extraUsageView `json:"extra_usage,omitempty"`
	ObservedAt  string          `json:"observed_at,omitempty"`
}

type quotaCache struct {
	mu      sync.Mutex
	entries map[string]cachedQuota
}

type cachedQuota struct {
	payload   quotaResponse
	fetchedAt time.Time
}

func newQuotaCache() *quotaCache {
	return &quotaCache{entries: map[string]cachedQuota{}}
}

func serveQuota(request managementRequest) managementResponse {
	runtime, err := currentRuntime()
	if err != nil {
		return jsonError(http.StatusServiceUnavailable, "plugin is not configured")
	}
	key, status, message := extractAPIKey(request.Headers, request.Query)
	if status != 0 {
		return jsonError(status, message)
	}
	allow, ok := authorizePoolKey(runtime.policy, key)
	if !ok {
		return jsonError(http.StatusUnauthorized, "invalid API key")
	}
	payload, err := loadPoolQuota(runtime, key, allow, request.HostCallbackID)
	if err != nil {
		return jsonError(http.StatusBadGateway, err.Error())
	}
	return jsonResponse(http.StatusOK, payload)
}

func loadPoolQuota(runtime *pluginRuntime, key string, allow *binding, callbackID string) (quotaResponse, error) {
	cacheKey := strings.ToLower(strings.TrimSpace(key))
	if cached, retryAfter, ok := runtime.cache.lookup(cacheKey, runtime.policy.refreshIntervalSeconds); ok {
		cached.Cached = true
		cached.RetryAfterSeconds = retryAfter
		return cached, nil
	}
	files, err := activeHost.AuthList(callbackID)
	if err != nil {
		return quotaResponse{}, err
	}
	accounts := filterPoolAccounts(files, allow)
	response := quotaResponse{
		Accounts:   make([]accountQuota, 0, len(accounts)),
		ObservedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for _, file := range accounts {
		response.Accounts = append(response.Accounts, buildAccountQuota(file, callbackID))
	}
	runtime.cache.store(cacheKey, response)
	response.RetryAfterSeconds = runtime.policy.refreshIntervalSeconds
	return response, nil
}

func buildAccountQuota(file authFile, callbackID string) accountQuota {
	account := accountQuota{
		Name:        displayName(file),
		Type:        file.Type,
		Disabled:    file.Disabled,
		Unavailable: file.Unavailable,
		Status:      "ok",
	}
	if account.Type == "" {
		account.Type = file.Provider
	}
	if !isClaudeAccount(file) {
		account.Status = "unsupported"
		account.Error = "quota is available for Claude accounts only"
		return account
	}
	if strings.TrimSpace(file.AuthIndex) == "" {
		account.Status = "error"
		account.Error = "missing auth index"
		return account
	}
	raw, err := activeHost.AuthGet(callbackID, file.AuthIndex)
	if err != nil {
		account.Status = "error"
		account.Error = "unable to read credential"
		return account
	}
	token := extractAccessToken(raw)
	if token == "" {
		account.Status = "error"
		account.Error = "claude access token is missing"
		return account
	}
	view, err := fetchClaudeQuota(activeHost, callbackID, token)
	if err != nil {
		account.Status = "error"
		account.Error = err.Error()
		return account
	}
	account.PlanType = view.PlanType
	account.Windows = view.Windows
	account.ExtraUsage = view.ExtraUsage
	account.ObservedAt = view.ObservedAt
	return account
}

func (c *quotaCache) lookup(key string, intervalSeconds int) (quotaResponse, int, bool) {
	if c == nil {
		return quotaResponse{}, 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return quotaResponse{}, 0, false
	}
	elapsed := time.Since(entry.fetchedAt)
	interval := time.Duration(intervalSeconds) * time.Second
	if elapsed >= interval {
		return quotaResponse{}, 0, false
	}
	retryAfter := int((interval - elapsed).Seconds())
	if retryAfter < 1 {
		retryAfter = 1
	}
	return entry.payload, retryAfter, true
}

func (c *quotaCache) store(key string, payload quotaResponse) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	payload.Cached = false
	c.entries[key] = cachedQuota{payload: payload, fetchedAt: time.Now()}
}
