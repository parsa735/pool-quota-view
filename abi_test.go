package main

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestRegistrationDoesNotDeclareScheduler(t *testing.T) {
	yaml := "bindings:\n  - sk-a=claude-a*.json\n"
	out := handleConfigure([]byte(`{"config_yaml":"` + base64.StdEncoding.EncodeToString([]byte(yaml)) + `"}`))
	var env envelope
	if err := json.Unmarshal(out, &env); err != nil || !env.OK {
		t.Fatalf("configure failed: %s", out)
	}
	var reg registration
	if err := json.Unmarshal(env.Result, &reg); err != nil {
		t.Fatal(err)
	}
	if !reg.Capabilities.ManagementAPI || reg.Capabilities.Scheduler {
		t.Fatalf("capabilities = %+v", reg.Capabilities)
	}
	if reg.SchemaVersion < 6 {
		t.Fatalf("schema version = %d", reg.SchemaVersion)
	}
	if reg.Metadata.GitHubRepository != "https://github.com/parsa735/pool-quota-view" {
		t.Fatalf("repository = %q", reg.Metadata.GitHubRepository)
	}
}

func TestManagementRegisterPaths(t *testing.T) {
	out := dispatch("management.register", nil)
	var env envelope
	if err := json.Unmarshal(out, &env); err != nil || !env.OK {
		t.Fatalf("register failed: %s", out)
	}
	var reg managementRegistration
	if err := json.Unmarshal(env.Result, &reg); err != nil {
		t.Fatal(err)
	}
	if len(reg.Resources) != 2 || reg.Resources[0].Path != indexPath || reg.Resources[1].Path != quotaPath {
		t.Fatalf("resources = %+v", reg.Resources)
	}
}
