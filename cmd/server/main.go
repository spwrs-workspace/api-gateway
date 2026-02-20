package main

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"

	"api-gateway/internal/config"
	"api-gateway/internal/health"
	"api-gateway/internal/middleware"
	"api-gateway/internal/ratelimit"
	"api-gateway/internal/redis"
)

func main() {
	cfg := config.Load()

	redis.Init(cfg.RedisAddr)

	r := gin.New()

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
	limiter := ratelimit.NewSlidingLuaLimiter(redis.Client, policyConfig)

	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.Logging())
	r.Use(middleware.APIKeyAuth())

	r.Use(limiter.Middleware())

	r.GET("/health", health.Handler)

	r.GET("/orders", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "orders ok"})
	})


	log.Printf("server starting on :%s", cfg.ServerPort)
	if err := r.Run(":" + cfg.ServerPort); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
