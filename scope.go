package main

import "strings"

type authFile struct {
	ID          string `json:"id"`
	AuthIndex   string `json:"auth_index"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Provider    string `json:"provider"`
	Label       string `json:"label"`
	Email       string `json:"email"`
	Disabled    bool   `json:"disabled"`
	Unavailable bool   `json:"unavailable"`
}

func filterPoolAccounts(files []authFile, allow *binding) []authFile {
	if allow == nil {
		return nil
	}
	out := make([]authFile, 0)
	for _, file := range files {
		if allow.matches(file.ID) || allow.matches(file.Name) {
			out = append(out, file)
		}
	}
	return out
}

func isClaudeAccount(file authFile) bool {
	values := []string{file.Type, file.Provider, file.Name, file.ID, file.Label}
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), "claude") {
			return true
		}
	}
	return false
}

func displayName(file authFile) string {
	if name := strings.TrimSpace(file.Name); name != "" {
		return name
	}
	if id := strings.TrimSpace(file.ID); id != "" {
		return id
	}
	return "unknown"
}
