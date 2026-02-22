package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"api-gateway/internal/metrics"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// type SlidingLuaLimiter struct {
// 	client *redis.Client
// 	limit  int
// 	window time.Duration
// }

type SlidingLuaLimiter struct {
	client       *redis.Client
	policyConfig PolicyConfig
	failureMode  FailureMode
	breaker      *CircuitBreaker
}

//	func NewSlidingLuaLimiter(client *redis.Client, limit int, window time.Duration) *SlidingLuaLimiter {
//		return &SlidingLuaLimiter{
//			client: client,
//			limit:  limit,
//			window: window,
//		}
//	}
func NewSlidingLuaLimiter(client *redis.Client, config PolicyConfig, mode FailureMode) *SlidingLuaLimiter {
	return &SlidingLuaLimiter{
		client:       client,
		policyConfig: config,
		failureMode:  mode,
		// breaker: &CircuitBreaker{
		// 	threshold: 3,                  // 3 consecutive failures
		// 	cooldown:  10 * time.Second,   // stay open for 10s
		// 	state:   "closed",
		// },
		breaker: &CircuitBreaker{
			windowSize:     20,
			errorThreshold: 0.5, // 50%
			requests:       make([]bool, 20),
			cooldown:       10 * time.Second,
			state:          "closed",
		},
	}
}

var slidingLuaScript = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local member = ARGV[4]

local window_start = now - window

redis.call("ZREMRANGEBYSCORE", key, 0, window_start)

local count = redis.call("ZCARD", key)

if count >= limit then
	return {0, count}
end

redis.call("ZADD", key, now, member)
redis.call("EXPIRE", key, math.floor(window / 1000))

return {1, count + 1}
`)

func (l *SlidingLuaLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {

		start := time.Now()

		// apiKey := c.GetHeader("X-API-Key")
		apiKey := c.GetHeader("X-API-Key")
		route := c.FullPath()
		tier := detectTier(apiKey)

		routePolicies, ok := l.policyConfig.Routes[route]
		if !ok {
			c.Next()
			return
		}

		policy, ok := routePolicies[tier]
		if !ok {
			c.Next()
			return
		}

		// key := fmt.Sprintf("rate_limit:%s", apiKey)
		key := fmt.Sprintf("rate_limit:%s:%s:%s", route, tier, apiKey)

		now := time.Now().UnixMilli()
		member := uuid.NewString()

		ctx := context.Background()

		// result, err := slidingLuaScript.Run(
		// 	ctx,
		// 	l.client,
		// 	[]string{key},
		// 	now,
		// 	l.window.Milliseconds(),
		// 	l.limit,
		// 	member,
		// ).Result()

		// if err != nil {
		// 	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
		// 		"error": "rate limiter error",
		// 	})
		// 	return
		// }

		// allowed := result.(int64)

		// if allowed == 0 {
		// 	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
		// 		"error": "rate limit exceeded",
		// 	})
		// 	return
		// }

		// result, err := slidingLuaScript.Run(
		// 	ctx,
		// 	l.client,
		// 	[]string{key},
		// 	now,
		// 	l.window.Milliseconds(),
		// 	l.limit,
		// 	member,
		// ).Result()

		if !l.breaker.AllowRequest() {
			if l.failureMode == FailOpen {
				c.Next()
				return
			}
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error": "rate limiter unavailable",
			})
			return
		}

		result, err := slidingLuaScript.Run(
			ctx,
			l.client,
			[]string{key},
			now,
			policy.Window.Milliseconds(),
			policy.Limit,
			member,
		).Result()

		if err != nil {
			metrics.RedisErrorsTotal.Inc()

			// l.breaker.RecordFailure()
			l.breaker.RecordResult(true)

			if l.failureMode == FailOpen {
				// allow request, bypass limiter
				c.Next()
				return
			}

			// Fail closed
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error": "rate limiter error",
			})
			return
		}

		// l.breaker.RecordSuccess()
		l.breaker.RecordResult(false)

		res := result.([]interface{})
		allowed := res[0].(int64)
		currentCount := res[1].(int64)

		// remaining := l.limit - int(currentCount)
		remaining := policy.Limit - int(currentCount)

		// resetTime := now + l.window.Milliseconds()
		resetTime := now + policy.Window.Milliseconds()

		c.Header("X-RateLimit-Limit", fmt.Sprintf("%d", policy.Limit))
		c.Header("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))
		c.Header("X-RateLimit-Reset", fmt.Sprintf("%d", resetTime))

		status := "allowed"
		if allowed == 0 {
			status = "blocked"
		}

		metrics.RequestTotal.WithLabelValues(route, tier, status).Inc()
		metrics.RequestDuration.WithLabelValues(route).Observe(time.Since(start).Seconds())

		if allowed == 0 {
			metrics.RateLimitBlocked.WithLabelValues(route, tier).Inc()
			c.Header("Retry-After", fmt.Sprintf("%d", int(policy.Window.Seconds())))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded",
			})
			return
		}
		c.Next()
	}
}

func detectTier(apiKey string) string {
	if strings.HasPrefix(apiKey, "premium-") {
		return "premium"
	}
	return "free"
}
