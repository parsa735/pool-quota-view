package main

import (
	"fmt"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	defaultRefreshIntervalSeconds = 30
	minRefreshIntervalSeconds     = 5
)

type pluginConfig struct {
	Bindings                  bindingList `yaml:"bindings"`
	RefreshMinIntervalSeconds int         `yaml:"refresh_min_interval_seconds"`
}

type bindingList []bindingRule

type bindingRule struct {
	Key   string   `yaml:"key"`
	Allow []string `yaml:"allow"`
}

type policy struct {
	byKey                  map[string]*binding
	refreshIntervalSeconds int
}

type binding struct {
	patterns []string
}

func (l *bindingList) UnmarshalYAML(node *yaml.Node) error {
	*l = nil
	for i, item := range node.Content {
		var rule bindingRule
		switch item.Tag {
		case "!!str":
			parts := strings.SplitN(item.Value, "=", 2)
			if len(parts) != 2 {
				return fmt.Errorf("bindings[%d]: compact entry must be \"key=glob1,glob2\"", i)
			}
			rule.Key = strings.TrimSpace(parts[0])
			for _, allow := range strings.Split(parts[1], ",") {
				if allow = strings.TrimSpace(allow); allow != "" {
					rule.Allow = append(rule.Allow, allow)
				}
			}
		case "!!map":
			if err := item.Decode(&rule); err != nil {
				return fmt.Errorf("bindings[%d]: %w", i, err)
			}
		default:
			return fmt.Errorf("bindings[%d]: must be a string or a mapping", i)
		}
		*l = append(*l, rule)
	}
	return nil
}

func parsePolicy(raw []byte) (*policy, error) {
	var cfg pluginConfig
	if len(raw) > 0 {
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return nil, fmt.Errorf("parse config: %w", err)
		}
	}
	interval := cfg.RefreshMinIntervalSeconds
	if interval == 0 {
		interval = defaultRefreshIntervalSeconds
	}
	if interval < minRefreshIntervalSeconds {
		return nil, fmt.Errorf("refresh_min_interval_seconds must be at least %d", minRefreshIntervalSeconds)
	}
	parsed := &policy{
		byKey:                  make(map[string]*binding, len(cfg.Bindings)),
		refreshIntervalSeconds: interval,
	}
	for i, rule := range cfg.Bindings {
		key := strings.TrimSpace(rule.Key)
		if key == "" {
			return nil, fmt.Errorf("bindings[%d]: key is required", i)
		}
		patterns := make([]string, 0, len(rule.Allow))
		for _, allow := range rule.Allow {
			allow = strings.ToLower(strings.TrimSpace(allow))
			if allow == "" {
				continue
			}
			if _, err := path.Match(allow, "x"); err != nil {
				return nil, fmt.Errorf("bindings[%d]: invalid glob %q: %w", i, allow, err)
			}
			patterns = append(patterns, allow)
		}
		if len(patterns) == 0 {
			return nil, fmt.Errorf("bindings[%d]: at least one allow pattern is required", i)
		}
		lookup := strings.ToLower(key)
		if _, exists := parsed.byKey[lookup]; exists {
			return nil, fmt.Errorf("bindings[%d]: duplicate key", i)
		}
		parsed.byKey[lookup] = &binding{patterns: patterns}
	}
	return parsed, nil
}

func (p *policy) bindingFor(key string) *binding {
	if p == nil || key == "" {
		return nil
	}
	return p.byKey[strings.ToLower(strings.TrimSpace(key))]
}

func (b *binding) matches(id string) bool {
	if b == nil {
		return false
	}
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return false
	}
	for _, pattern := range b.patterns {
		if ok, err := path.Match(pattern, id); err == nil && ok {
			return true
		}
	}
	return false
}
