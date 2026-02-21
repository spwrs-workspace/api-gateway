package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
)

var (
	RequestTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"route", "tier", "status"},
	)

	RequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "gateway_request_duration_seconds",
			Help:    "Request duration",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"route"},
	)

	RateLimitBlocked = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_rate_limit_blocked_total",
			Help: "Total number of blocked requests",
		},
		[]string{"route", "tier"},
	)
)

func Init() {
	prometheus.MustRegister(RequestTotal)
	prometheus.MustRegister(RequestDuration)
	prometheus.MustRegister(RateLimitBlocked)
}