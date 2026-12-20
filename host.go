package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type hostClient interface {
	AuthList(callbackID string) ([]authFile, error)
	AuthGet(callbackID, authIndex string) (json.RawMessage, error)
	HTTPDo(callbackID, method, rawURL string, headers http.Header) (int, []byte, error)
}

var activeHost hostClient = cgoHost{}

type cgoHost struct{}

type hostEnvelope struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *envelopeError  `json:"error,omitempty"`
}

type authListResult struct {
	Files []authFile `json:"files"`
}

type authGetResult struct {
	AuthIndex string          `json:"auth_index"`
	Name      string          `json:"name"`
	JSON      json.RawMessage `json:"json"`
}

func (cgoHost) AuthList(callbackID string) ([]authFile, error) {
	payload := map[string]any{}
	if callbackID != "" {
		payload["host_callback_id"] = callbackID
	}
	var out authListResult
	if err := callHostJSON("host.auth.list", payload, &out); err != nil {
		return nil, err
	}
	return out.Files, nil
}

func (cgoHost) AuthGet(callbackID, authIndex string) (json.RawMessage, error) {
	payload := map[string]any{"auth_index": authIndex}
	if callbackID != "" {
		payload["host_callback_id"] = callbackID
	}
	var out authGetResult
	if err := callHostJSON("host.auth.get", payload, &out); err != nil {
		return nil, err
	}
	return out.JSON, nil
}

func (cgoHost) HTTPDo(callbackID, method, rawURL string, headers http.Header) (int, []byte, error) {
	payload := map[string]any{
		"method":  method,
		"url":     rawURL,
		"headers": headers,
	}
	if callbackID != "" {
		payload["host_callback_id"] = callbackID
	}
	raw, err := callHostResult("host.http.do", payload)
	if err != nil {
		return 0, nil, err
	}
	return decodeHTTPResult(raw)
}

func decodeHTTPResult(raw json.RawMessage) (int, []byte, error) {
	var pascal struct {
		StatusCode int    `json:"StatusCode"`
		Body       []byte `json:"Body"`
	}
	if err := json.Unmarshal(raw, &pascal); err != nil {
		return 0, nil, err
	}
	if pascal.StatusCode != 0 || len(pascal.Body) > 0 {
		return pascal.StatusCode, pascal.Body, nil
	}
	var snake struct {
		StatusCode int    `json:"status_code"`
		Body       []byte `json:"body"`
	}
	if err := json.Unmarshal(raw, &snake); err != nil {
		return 0, nil, err
	}
	return snake.StatusCode, snake.Body, nil
}

func callHostJSON(method string, payload any, dest any) error {
	raw, err := callHostResult(method, payload)
	if err != nil {
		return err
	}
	if dest == nil {
		return nil
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("decode host callback result %s: %w", method, err)
	}
	return nil
}

func callHostResult(method string, payload any) (json.RawMessage, error) {
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal host callback %s: %w", method, err)
	}
	rawResponse, err := callHostRaw(method, rawPayload)
	if err != nil && len(rawResponse) == 0 {
		return nil, err
	}
	var env hostEnvelope
	if unmarshalErr := json.Unmarshal(rawResponse, &env); unmarshalErr != nil {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("decode host callback %s: %w", method, unmarshalErr)
	}
	if !env.OK {
		if env.Error != nil {
			return nil, fmt.Errorf("%s: %s", env.Error.Code, env.Error.Message)
		}
		return nil, fmt.Errorf("host callback %s failed", method)
	}
	return env.Result, nil
}
