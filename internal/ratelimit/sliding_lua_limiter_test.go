package ratelimit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	tcred "github.com/testcontainers/testcontainers-go/modules/redis"
)

func setupRedisContainer(t *testing.T) (*goredis.Client, func()) {
	ctx := context.Background()

	container, err := tcred.Run(ctx,
		"redis:7-alpine",
	)
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}

	endpoint, err := container.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("failed to get redis endpoint: %v", err)
	}

	client := goredis.NewClient(&goredis.Options{
		Addr: endpoint,
	})

	cleanup := func() {
		client.Close()
		container.Terminate(ctx)
	}

	return client, cleanup
}

func setupTestRouter(client *goredis.Client) *gin.Engine {
	gin.SetMode(gin.TestMode)

	policyConfig := PolicyConfig{
		Routes: map[string]map[string]Policy{
			"/health": {
				"free": {
					Limit:  2,
					Window: 5 * time.Second,
				},
			},
		},
	}

	limiter := NewSlidingLuaLimiter(client, policyConfig)

	r := gin.New()
	r.Use(limiter.Middleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})

	return r
}

func TestSlidingLimiter_AllowsWithinLimit(t *testing.T) {
	// client := redis.NewClient(&redis.Options{
	// 	Addr: "localhost:6379",
	// })

	client, cleanup := setupRedisContainer(t)
	defer cleanup()

	router := setupTestRouter(client)

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set("X-API-Key", "user1")

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
	}
}

func TestSlidingLimiter_BlocksAfterLimit(t *testing.T) {
	// client := redis.NewClient(&redis.Options{
	// 	Addr: "localhost:6379",
	// })

	client, cleanup := setupRedisContainer(t)
defer cleanup()

	router := setupTestRouter(client)

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set("X-API-Key", "user2")

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if i < 2 {
			assert.Equal(t, http.StatusOK, w.Code)
		} else {
			assert.Equal(t, http.StatusTooManyRequests, w.Code)
		}
	}
}

func TestRouteIsolation(t *testing.T) {
	// client := redis.NewClient(&redis.Options{
	// 	Addr: "localhost:6379",
	// })

	client, cleanup := setupRedisContainer(t)
defer cleanup()

	gin.SetMode(gin.TestMode)

	policyConfig := PolicyConfig{
		Routes: map[string]map[string]Policy{
			"/health": {
				"free": {Limit: 2, Window: 5 * time.Second},
			},
			"/orders": {
				"free": {Limit: 1, Window: 5 * time.Second},
			},
		},
	}

	limiter := NewSlidingLuaLimiter(client, policyConfig)

	r := gin.New()
	r.Use(limiter.Middleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})

	r.GET("/orders", func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})

	// Hit /health twice (allowed)
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set("X-API-Key", "userA")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	}

	// Hit /orders once (allowed)
	req := httptest.NewRequest(http.MethodGet, "/orders", nil)
	req.Header.Set("X-API-Key", "userA")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	// Second /orders should block
	req = httptest.NewRequest(http.MethodGet, "/orders", nil)
	req.Header.Set("X-API-Key", "userA")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
}

func TestTierBasedLimits(t *testing.T) {
	// client := redis.NewClient(&redis.Options{
	// 	Addr: "localhost:6379",
	// })

	client, cleanup := setupRedisContainer(t)
defer cleanup()

	gin.SetMode(gin.TestMode)

	policyConfig := PolicyConfig{
		Routes: map[string]map[string]Policy{
			"/health": {
				"free":    {Limit: 1, Window: 5 * time.Second},
				"premium": {Limit: 3, Window: 5 * time.Second},
			},
		},
	}

	limiter := NewSlidingLuaLimiter(client, policyConfig)

	r := gin.New()
	r.Use(limiter.Middleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})

	// Free user
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-API-Key", "userB")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	req = httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-API-Key", "userB")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)

	// Premium user
	for i := 0; i < 3; i++ {
		req = httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set("X-API-Key", "premium-userB")
		w = httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	}
}

func TestSlidingWindowReset(t *testing.T) {
	// client := redis.NewClient(&redis.Options{
	// 	Addr: "localhost:6379",
	// })

	client, cleanup := setupRedisContainer(t)
defer cleanup()

	gin.SetMode(gin.TestMode)

	policyConfig := PolicyConfig{
		Routes: map[string]map[string]Policy{
			"/health": {
				"free": {Limit: 1, Window: 2 * time.Second},
			},
		},
	}

	limiter := NewSlidingLuaLimiter(client, policyConfig)

	r := gin.New()
	r.Use(limiter.Middleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})

	// First request allowed
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-API-Key", "userC")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	// Second immediately blocked
	req = httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-API-Key", "userC")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)

	// Wait for window to expire
	time.Sleep(3 * time.Second)

	// Should allow again
	req = httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-API-Key", "userC")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRateLimitHeaders(t *testing.T) {
	// client := redis.NewClient(&redis.Options{
	// 	Addr: "localhost:6379",
	// })

	client, cleanup := setupRedisContainer(t)
defer cleanup()

	gin.SetMode(gin.TestMode)

	policyConfig := PolicyConfig{
		Routes: map[string]map[string]Policy{
			"/health": {
				"free": {Limit: 2, Window: 5 * time.Second},
			},
		},
	}

	limiter := NewSlidingLuaLimiter(client, policyConfig)

	r := gin.New()
	r.Use(limiter.Middleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-API-Key", "userD")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.NotEmpty(t, w.Header().Get("X-RateLimit-Limit"))
	assert.NotEmpty(t, w.Header().Get("X-RateLimit-Remaining"))
	assert.NotEmpty(t, w.Header().Get("X-RateLimit-Reset"))
}

func TestUserIsolation(t *testing.T) {
	// client := redis.NewClient(&redis.Options{
	// 	Addr: "localhost:6379",
	// })

	client, cleanup := setupRedisContainer(t)
defer cleanup()

	gin.SetMode(gin.TestMode)

	policyConfig := PolicyConfig{
		Routes: map[string]map[string]Policy{
			"/health": {
				"free": {Limit: 1, Window: 5 * time.Second},
			},
		},
	}

	limiter := NewSlidingLuaLimiter(client, policyConfig)

	r := gin.New()
	r.Use(limiter.Middleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})

	// user1 consumes limit
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-API-Key", "user1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	// user2 should still be allowed
	req = httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("X-API-Key", "user2")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}
