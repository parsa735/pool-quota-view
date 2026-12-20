package main

import (
	"strings"
	"testing"
)

func TestIndexPageContract(t *testing.T) {
	page := string(renderIndexPage())
	for _, want := range []string{"Refresh quotas on this page", "Quota windows", "sessionStorage", "Authorization"} {
		if !strings.Contains(page, want) {
			t.Fatalf("page missing %q", want)
		}
	}
	for _, forbidden := range []string{"Reset limits", "localStorage", "management key"} {
		if strings.Contains(page, forbidden) {
			t.Fatalf("page contains forbidden %q", forbidden)
		}
	}
}
