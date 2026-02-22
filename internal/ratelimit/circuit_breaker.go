package ratelimit

import (
	"time"
)

// 
type CircuitBreaker struct {
	windowSize     int
	errorThreshold float64
	requests       []bool
	index          int
	count          int

	state      string
	openUntil  time.Time
	cooldown   time.Duration
}

func (cb *CircuitBreaker) AllowRequest() bool {
	if cb.state == "open" {
		if time.Now().After(cb.openUntil) {
			cb.state = "closed"
			// cb.failures = 0
			cb.reset()
			return true
		}
		return false
	}
	return true
}

// func (cb *CircuitBreaker) RecordFailure() {
// 	cb.failures++
// 	if cb.failures >= cb.threshold {
// 		cb.state = "open"
// 		cb.openUntil = time.Now().Add(cb.cooldown)
// 	}
// }

// func (cb *CircuitBreaker) RecordSuccess() {
// 	cb.failures = 0
// }

func (cb *CircuitBreaker) reset() {
	cb.requests = make([]bool, cb.windowSize)
	cb.index = 0
	cb.count = 0
}

func (cb *CircuitBreaker) RecordResult(failed bool) {
	if cb.state == "open" {
		return
	}

	cb.requests[cb.index] = failed
	cb.index = (cb.index + 1) % cb.windowSize

	if cb.count < cb.windowSize {
		cb.count++
	}

	failures := 0
	for i := 0; i < cb.count; i++ {
		if cb.requests[i] {
			failures++
		}
	}

	errorRate := float64(failures) / float64(cb.count)

	if cb.count == cb.windowSize && errorRate >= cb.errorThreshold {
		cb.state = "open"
		cb.openUntil = time.Now().Add(cb.cooldown)
	}
}

