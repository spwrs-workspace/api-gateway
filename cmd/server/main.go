package main

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"

	"api-gateway/internal/config"
	"api-gateway/internal/health"
	"api-gateway/internal/metrics"
	"api-gateway/internal/middleware"
	"api-gateway/internal/ratelimit"
	"api-gateway/internal/redis"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	cfg := config.Load()
	metrics.Init()

	redis.Init(cfg.RedisAddr)

	r := gin.New()

	// Global middleware (safe for all routes)
	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.Logging())

	// 1️⃣ Public route (no auth, no rate limit)
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// 2️⃣ Protected API group
	api := r.Group("/")

	policyConfig := ratelimit.PolicyConfig{
		Routes: map[string]map[string]ratelimit.Policy{
			"/health": {
				"free": {
					Limit:  5,
					Window: 10 * time.Second,
				},
				"premium": {
					Limit:  20,
					Window: 10 * time.Second,
				},
			},
			"/orders": {
				"free": {
					Limit:  2,
					Window: 10 * time.Second,
				},
				"premium": {
					Limit:  10,
					Window: 10 * time.Second,
				},
			},
		},
	}

	// limiter := ratelimit.NewLimiter() // lack of centralized limiting inside multiple gateway instances
	// limiter := ratelimit.NewRedisLimiter(redis.Client, 5, 10*time.Second) //boundry burst problem
	// limiter := ratelimit.NewSlidingWindowLimiter(redis.Client, 5, 10*time.Second) // non atomic ops
	// limiter := ratelimit.NewSlidingLuaLimiter(redis.Client, 5, 10*time.Second)
	limiter := ratelimit.NewSlidingLuaLimiter(redis.Client, policyConfig, ratelimit.FailOpen) // configurable

	// Apply only to API group
	api.Use(middleware.APIKeyAuth())
	api.Use(limiter.Middleware())

	api.GET("/health", health.Handler)

	api.GET("/orders", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "orders ok"})
	})

	log.Printf("server starting on :%s", cfg.ServerPort)
	if err := r.Run(":" + cfg.ServerPort); err != nil {
		log.Fatalf("server failed: %v", err)
	}

}
