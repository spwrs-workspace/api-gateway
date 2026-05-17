# API Gateway

A lightweight HTTP API gateway built with Go and Gin, featuring Redis-backed sliding-window rate limiting, API key authentication, Prometheus metrics, and Docker Compose orchestration with nginx.

## Tech Stack

| Layer | Technology |
|-------|------------|
| Language | Go 1.24 |
| HTTP Framework | Gin v1.11 |
| Rate Limit Store | Redis 7 (go-redis v9) |
| Metrics | Prometheus client_golang |
| Containerization | Docker (multi-stage, distroless) + Docker Compose |
| Reverse Proxy | nginx |
| Testing | testify + testcontainers-go (Redis module) |

## Features

- **API Key Authentication** — Requests to protected routes require an `X-API-Key` header
- **Tiered Rate Limiting** — Per-route, per-tier, per-key sliding-window limits via atomic Redis Lua scripts
- **Tier Detection** — Keys prefixed with `premium-` get premium-tier policies; all others get free-tier limits
- **Failure Handling** — Configurable fail-open or fail-closed when Redis is unavailable, with a circuit breaker around limiter calls
- **Rate Limit Headers** — Standard `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`, and `Retry-After` on blocked requests
- **Prometheus Metrics** — Request counts by route/tier/status, latency histograms, block counts, Redis error tracking at `/metrics`
- **Request Tracing** — `X-Request-ID` propagation (uses existing header or generates a UUID)
- **Structured Logging** — Request method, path, status, and latency on every request

## Project Structure

```
api-gateway/
├── cmd/
│   └── server/
│       └── main.go                  # Entrypoint: config, wiring, route registration
├── internal/
│   ├── config/
│   │   └── config.go                # Environment-based configuration
│   ├── health/
│   │   └── handler.go               # Health check endpoint
│   ├── metrics/
│   │   └── metrics.go               # Prometheus metric registration
│   ├── middleware/
│   │   ├── auth.go                  # X-API-Key authentication
│   │   ├── logging.go               # Request logging + latency
│   │   └── request_id.go            # X-Request-ID propagation
│   ├── ratelimit/
│   │   ├── bucket.go                # In-memory token bucket (alternative)
│   │   ├── circuit_breaker.go       # Circuit breaker for Redis failures
│   │   ├── failure_modes.go         # FailOpen / FailClose strategies
│   │   ├── middleware.go            # In-process rate limiter
│   │   ├── policy.go                # Route x tier policy definitions
│   │   ├── redis_limiter.go         # Fixed-window INCR limiter
│   │   ├── sliding_limiter.go       # ZSET sliding window (non-atomic)
│   │   └── sliding_lua_limiter.go   # Lua atomic sliding window (active)
│   └── redis/
│       └── client.go                # Redis client init + health ping
├── docker/
│   └── Dockerfile                   # Multi-stage: golang:1.24-alpine -> distroless
├── docker-compose.yml               # gateway + redis + nginx
├── nginx.conf                       # Reverse proxy to gateway
├── go.mod
└── go.sum
```

## Routes

| Method | Path | Auth | Rate Limited | Description |
|--------|------|------|--------------|-------------|
| GET | `/metrics` | No | No | Prometheus scrape endpoint |
| GET | `/health` | Yes | Yes | Health check |
| GET | `/orders` | Yes | Yes | Stub orders endpoint |

## Rate Limit Policies

Policies are defined per route and tier in `cmd/server/main.go`:

| Route | Tier | Limit | Window |
|-------|------|-------|--------|
| `/health` | free | 5 | 10s |
| `/health` | premium | 20 | 10s |
| `/orders` | free | 2 | 10s |
| `/orders` | premium | 10 | 10s |

Routes not present in the policy config pass through without rate limiting.

## Rate Limiter Implementations

The repo contains multiple limiter implementations, each addressing limitations of the previous:

1. **In-memory token bucket** (`bucket.go` + `middleware.go`) — Simple but doesn't work across multiple gateway replicas
2. **Redis fixed-window** (`redis_limiter.go`) — Centralized but suffers from boundary burst problems
3. **Redis sliding window** (`sliding_limiter.go`) — Better accuracy but uses non-atomic Redis operations
4. **Redis Lua sliding window** (`sliding_lua_limiter.go`) — **Active implementation**. Atomic ZSET operations via a Lua script with configurable fail-open/fail-closed behavior

## Getting Started

### Prerequisites

- Go 1.24+
- Redis 7+ (for rate limiting)
- Docker and Docker Compose (for containerized setup)

### Run with Docker Compose

```bash
docker compose up --build
```

This starts nginx on `localhost:8080`, proxying to the gateway, with Redis as the backing store.

### Run Locally

```bash
# Start a Redis instance
redis-server

# Set environment variables
export SERVER_PORT=8080
export REDIS_ADDR=localhost:6379

# Run the gateway
go run ./cmd/server
```

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `SERVER_PORT` | `8080` | HTTP listen port |
| `REDIS_ADDR` | `redis:6379` | Redis connection address |

### Build

```bash
go build -o server ./cmd/server
```

### Test

```bash
go test ./...
```

> Tests use testcontainers-go to spin up a Redis instance, so Docker must be running.

## Usage Examples

```bash
# Health check (free tier)
curl -H "X-API-Key: my-key" http://localhost:8080/health

# Health check (premium tier — key starts with "premium-")
curl -H "X-API-Key: premium-my-key" http://localhost:8080/health

# Orders endpoint
curl -H "X-API-Key: my-key" http://localhost:8080/orders

# Prometheus metrics (no auth required)
curl http://localhost:8080/metrics
```

## Architecture

```
Client → nginx (:8080) → Go Gateway (:8080 internal)
                              │
                              ├── Middleware: Request ID → Logging → Auth → Rate Limit
                              │
                              ├── /metrics  (public, Prometheus)
                              ├── /health   (protected, rate limited)
                              └── /orders   (protected, rate limited)
                              │
                              └── Redis (sliding window state)
```

The gateway uses a layered middleware chain: request ID generation, structured logging, API key authentication, and rate limiting. The rate limiter checks per-route policies, determines the client tier from the key prefix, and enforces sliding-window limits atomically via a Redis Lua script. When Redis fails, the circuit breaker engages and the configured failure mode (open/closed) determines whether traffic is allowed through.
