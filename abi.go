package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
)

const (
	pluginName    = "pool-quota-view"
	pluginAuthor  = "parsa735"
	schemaVersion = 6
	indexPath     = "/index"
	quotaPath     = "/quota"
)

var pluginVersion = "0.1.0"

type envelope struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *envelopeError  `json:"error,omitempty"`
}

type envelopeError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"http_status,omitempty"`
}

type lifecycleRequest struct {
	ConfigYAML    []byte `json:"config_yaml"`
	SchemaVersion uint32 `json:"schema_version"`
}

type registration struct {
	SchemaVersion uint32                   `json:"schema_version"`
	Metadata      registrationMetadata     `json:"metadata"`
	Capabilities  registrationCapabilities `json:"capabilities"`
}

type registrationMetadata struct {
	Name             string        `json:"Name"`
	Version          string        `json:"Version"`
	Author           string        `json:"Author"`
	GitHubRepository string        `json:"GitHubRepository"`
	Description      string        `json:"Description,omitempty"`
	ConfigFields     []configField `json:"ConfigFields"`
}

type configField struct {
	Name        string `json:"Name"`
	Type        string `json:"Type"`
	Description string `json:"Description,omitempty"`
}

type registrationCapabilities struct {
	ManagementAPI bool `json:"management_api"`
	Scheduler     bool `json:"scheduler"`
}

type managementRegistration struct {
	Resources []managementResource `json:"resources,omitempty"`
}

type managementResource struct {
	Path        string `json:"Path"`
	Menu        string `json:"Menu,omitempty"`
	Description string `json:"Description,omitempty"`
}

type managementRequest struct {
	Method         string
	Path           string
	Headers        http.Header
	Query          url.Values
	Body           []byte
	HostCallbackID string `json:"host_callback_id,omitempty"`
}

type managementResponse struct {
	StatusCode int         `json:"StatusCode"`
	Headers    http.Header `json:"Headers"`
	Body       []byte      `json:"Body"`
}

var runtimeState atomic.Pointer[pluginRuntime]

type pluginRuntime struct {
	policy *policy
	cache  *quotaCache
}

func safeCall(method string, req []byte) (out []byte) {
	defer func() {
		if recovered := recover(); recovered != nil {
			out = errorEnvelope("plugin_panic", "pool-quota-view recovered from panic")
		}
	}()
	return dispatch(method, req)
}

func dispatch(method string, req []byte) []byte {
	switch method {
	case "plugin.register", "plugin.reconfigure":
		return handleConfigure(req)
	case "plugin.quiesce", "plugin.shutdown":
		return okEnvelope(map[string]any{})
	case "management.register":
		return okEnvelope(managementRegistration{
			Resources: []managementResource{
				{
					Path:        indexPath,
					Menu:        "Pool Quota",
					Description: "Pool-scoped Claude quota view. Users sign in with their own API key.",
				},
				{Path: quotaPath},
			},
		})
	case "management.handle":
		return handleManagement(req)
	default:
		return errorEnvelope("unknown_method", "unknown method: "+method)
	}
}

func handleConfigure(req []byte) []byte {
	var lr lifecycleRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &lr); err != nil {
			return errorEnvelope("invalid_request", "bad lifecycle payload: "+err.Error())
		}
	}
	parsed, err := parsePolicy(lr.ConfigYAML)
	if err != nil {
		runtimeState.Store(nil)
		return errorEnvelope("invalid_config", err.Error())
	}
	runtimeState.Store(&pluginRuntime{policy: parsed, cache: newQuotaCache()})
	return okEnvelope(pluginRegistration())
}

func pluginRegistration() registration {
	return registration{
		SchemaVersion: schemaVersion,
		Metadata: registrationMetadata{
			Name:             pluginName,
			Version:          pluginVersion,
			Author:           pluginAuthor,
			GitHubRepository: "https://github.com/parsa735/pool-quota-view",
			Description:      "Shows Claude quota for the accounts bound to the caller's API key.",
			ConfigFields: []configField{
				{
					Name:        "bindings",
					Type:        "array",
					Description: "Copy the key-account-bind list. Compact form: key=glob1,glob2",
				},
				{
					Name:        "refresh_min_interval_seconds",
					Type:        "integer",
					Description: "Minimum seconds between live quota refreshes for one API key. Default 30, minimum 5.",
				},
			},
		},
		Capabilities: registrationCapabilities{ManagementAPI: true, Scheduler: false},
	}
}

func handleManagement(req []byte) []byte {
	var request managementRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &request); err != nil {
			return errorEnvelope("invalid_request", "bad management payload: "+err.Error())
		}
	}
	resp := routeResource(request)
	return okEnvelope(resp)
}

func routeResource(request managementRequest) managementResponse {
	path := strings.TrimRight(request.Path, "/")
	switch {
	case strings.HasSuffix(path, indexPath) || strings.HasSuffix(path, "/pool-quota-view"):
		return htmlResponse(http.StatusOK, renderIndexPage())
	case strings.HasSuffix(path, quotaPath):
		return serveQuota(request)
	default:
		return jsonError(http.StatusNotFound, "not found")
	}
}

func htmlResponse(status int, body []byte) managementResponse {
	return managementResponse{
		StatusCode: status,
		Headers: http.Header{
			"Content-Type":  []string{"text/html; charset=utf-8"},
			"Cache-Control": []string{"no-store"},
		},
		Body: body,
	}
}

func jsonResponse(status int, payload any) managementResponse {
	raw, err := json.Marshal(payload)
	if err != nil {
		return jsonError(http.StatusInternalServerError, "encode response")
	}
	return managementResponse{
		StatusCode: status,
		Headers: http.Header{
			"Content-Type":  []string{"application/json; charset=utf-8"},
			"Cache-Control": []string{"no-store"},
		},
		Body: raw,
	}
}

func jsonError(status int, message string) managementResponse {
	return jsonResponse(status, map[string]string{"error": message})
}

func okEnvelope(result any) []byte {
	raw, err := json.Marshal(result)
	if err != nil {
		return errorEnvelope("json_error", err.Error())
	}
	out, err := json.Marshal(envelope{OK: true, Result: raw})
	if err != nil {
		return errorEnvelope("json_error", err.Error())
	}
	return out
}

func errorEnvelope(code, message string) []byte {
	out, _ := json.Marshal(envelope{Error: &envelopeError{Code: code, Message: message}})
	return out
}

func currentRuntime() (*pluginRuntime, error) {
	state := runtimeState.Load()
	if state == nil || state.policy == nil {
		return nil, fmt.Errorf("plugin is not configured")
	}
	return state, nil
}
