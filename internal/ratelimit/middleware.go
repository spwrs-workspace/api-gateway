package ratelimit

import (
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
)

type Limiter struct {
	buckets map[string]*Bucket
	mu      sync.Mutex
}

func NewLimiter() *Limiter {
	return &Limiter{
		buckets: make(map[string]*Bucket),
	}
}

func (l *Limiter) getBucket(key string) *Bucket {
	l.mu.Lock()
	defer l.mu.Unlock()

	bucket, exists := l.buckets[key]
	if !exists {
		bucket = NewBucket(5, 1) // capacity 5, refill 1/sec
		l.buckets[key] = bucket
	}
	return bucket
}

func (l *Limiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := c.GetHeader("X-API-Key")

		bucket := l.getBucket(apiKey)

		if !bucket.Allow() {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded",
			})
			return
		}

		c.Next()
	}
}