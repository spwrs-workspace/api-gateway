package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type SlidingWindowLimiter struct {
	client *redis.Client
	limit  int
	window time.Duration
}

func NewSlidingWindowLimiter(client *redis.Client, limit int, window time.Duration) *SlidingWindowLimiter {
	return &SlidingWindowLimiter{
		client: client,
		limit:  limit,
		window: window,
	}
}

func (l *SlidingWindowLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {

		apiKey := c.GetHeader("X-API-Key")
		key := fmt.Sprintf("rate_limit:%s", apiKey)

		ctx := context.Background()
		now := time.Now()
		windowStart := now.Add(-l.window).UnixMilli()

		// 1. Remove old entries
		l.client.ZRemRangeByScore(ctx, key, "0", fmt.Sprintf("%d", windowStart))

		// 2. Count current requests
		count, err := l.client.ZCard(ctx, key).Result()
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error": "rate limiter error",
			})
			return
		}

		if int(count) >= l.limit {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded",
			})
			return
		}

		// 3. Add current request
		member := uuid.NewString()
		l.client.ZAdd(ctx, key, redis.Z{
			Score:  float64(now.UnixMilli()),
			Member: member,
		})

		// 4. Ensure key expires
		l.client.Expire(ctx, key, l.window)

		c.Next()
	}
}