package ratelimit

import "time"

type Policy struct {
	Limit  int
	Window time.Duration
}

type PolicyConfig struct {
	Routes map[string]map[string]Policy
}
