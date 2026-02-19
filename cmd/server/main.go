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

	// limiter := ratelimit.NewLimiter() // lack of centralized limiting inside multiple gateway instances
	// limiter := ratelimit.NewRedisLimiter(redis.Client, 5, 10*time.Second) //boundry burst problem
	// limiter := ratelimit.NewSlidingWindowLimiter(redis.Client, 5, 10*time.Second) // non atomic ops
	limiter := ratelimit.NewSlidingLuaLimiter(redis.Client, 5, 10*time.Second)

	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.Logging())
	r.Use(middleware.APIKeyAuth())

	r.Use(limiter.Middleware())

	r.GET("/health", health.Handler)

	log.Printf("server starting on :%s", cfg.ServerPort)
	if err := r.Run(":" + cfg.ServerPort); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
