package main

import (
	"log"

	"github.com/gin-gonic/gin"

	"api-gateway/internal/config"
	"api-gateway/internal/health"
	"api-gateway/internal/redis"
)

func main() {
	cfg := config.Load()

	redis.Init(cfg.RedisAddr)

	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/health", health.Handler)

	log.Printf("server starting on :%s", cfg.ServerPort)
	if err := r.Run(":" + cfg.ServerPort); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
