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

type SlidingLuaLimiter struct {
	client *redis.Client
	limit  int
	window time.Duration
}

func NewSlidingLuaLimiter(client *redis.Client, limit int, window time.Duration) *SlidingLuaLimiter {
	return &SlidingLuaLimiter{
		client: client,
		limit:  limit,
		window: window,
	}
}

var slidingLuaScript = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local member = ARGV[4]

local window_start = now - window

-- remove old entries
redis.call("ZREMRANGEBYSCORE", key, 0, window_start)

-- count current entries
local count = redis.call("ZCARD", key)

if count >= limit then
	return 0
end

-- add new request
redis.call("ZADD", key, now, member)
redis.call("EXPIRE", key, math.floor(window / 1000))

return 1
`)

func (l *SlidingLuaLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {

		apiKey := c.GetHeader("X-API-Key")
		key := fmt.Sprintf("rate_limit:%s", apiKey)

		now := time.Now().UnixMilli()
		member := uuid.NewString()

		ctx := context.Background()

		result, err := slidingLuaScript.Run(
			ctx,
			l.client,
			[]string{key},
			now,
			l.window.Milliseconds(),
			l.limit,
			member,
		).Result()

		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error": "rate limiter error",
			})
			return
		}

		allowed := result.(int64)

		if allowed == 0 {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded",
			})
			return
		}

		c.Next()
	}
}
