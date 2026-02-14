package ratelimit

import (
	"sync"
	"time"
)

type Bucket struct {
	capacity     int
	tokens       int
	refillRate   int
	lastRefill   time.Time
	mu           sync.Mutex
}

func NewBucket(capacity int, refillRate int) *Bucket {
	return &Bucket{
		capacity:   capacity,
		tokens:     capacity,
		refillRate: refillRate,
		lastRefill: time.Now(),
	}
}

func (b *Bucket) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(b.lastRefill).Seconds()

	// Calculate tokens to add
	tokensToAdd := int(elapsed) * b.refillRate
	if tokensToAdd > 0 {
		b.tokens += tokensToAdd
		if b.tokens > b.capacity {
			b.tokens = b.capacity
		}
		b.lastRefill = now
	}

	if b.tokens > 0 {
		b.tokens--
		return true
	}

	return false
}