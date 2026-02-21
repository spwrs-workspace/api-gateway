package ratelimit

import (
	"time"
)

type CircuitBreaker struct {
	failures      int
	threshold     int
	openUntil     time.Time
	cooldown      time.Duration
	state         string // "closed", "open"
}

func (cb *CircuitBreaker) AllowRequest() bool {
	if cb.state == "open" {
		if time.Now().After(cb.openUntil) {
			cb.state = "closed"
			cb.failures = 0
			return true
		}
		return false
	}
	return true
}

func (cb *CircuitBreaker) RecordFailure() {
	cb.failures++
	if cb.failures >= cb.threshold {
		cb.state = "open"
		cb.openUntil = time.Now().Add(cb.cooldown)
	}
}

func (cb *CircuitBreaker) RecordSuccess() {
	cb.failures = 0
}

