package ratelimit

import (
	"sync"
	"time"
	"log"
)

type CircuitBreaker struct {
	windowDuration time.Duration
	errorThreshold float64
	minRequests    int

	requests []timeStampedResult

	state     string
	openUntil time.Time
	cooldown  time.Duration
	mu        sync.Mutex
}

type timeStampedResult struct {
	timestamp time.Time
	failed    bool
}

func (cb *CircuitBreaker) AllowRequest() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == "open" {
		if time.Now().After(cb.openUntil) {
			cb.state = "closed"
			// cb.failures = 0
			// cb.reset()
			cb.requests = nil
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

// func (cb *CircuitBreaker) reset() {
// 	cb.requests = make([]bool, cb.windowSize)
// 	cb.index = 0
// 	cb.count = 0
// }

func (cb *CircuitBreaker) RecordResult(failed bool) {

	cb.mu.Lock()
	defer cb.mu.Unlock()



	if cb.state == "open" {
		return
	}

	now := time.Now()

	// Add new result
	cb.requests = append(cb.requests, timeStampedResult{
		timestamp: now,
		failed:    failed,
	})

	// Remove old entries
	cutoff := now.Add(-cb.windowDuration)
	filtered := cb.requests[:0]

	for _, r := range cb.requests {
		if r.timestamp.After(cutoff) {
			filtered = append(filtered, r)
		}
	}
	cb.requests = filtered

	total := len(cb.requests)
	if total < cb.minRequests {
		return
	}

	failures := 0
	for _, r := range cb.requests {
		if r.failed {
			failures++
		}
	}

	log.Println("total:", total, "failures:", failures)

	errorRate := float64(failures) / float64(total)

	if errorRate >= cb.errorThreshold {
		cb.state = "open"
		cb.openUntil = now.Add(cb.cooldown)
	}
}
