package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	TotalRequests = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "route", "status"},
	)

	HTTPDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "Duration of HTTP requests in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "route", "status"},
	)

	TotalHTTPMethods = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_methods_total",
			Help: "Total number of requests per HTTP method",
		},
		[]string{"method"},
	)
)

func RegisterMetrics() {
	prometheus.MustRegister(
		TotalRequests,
		HTTPDuration,
		TotalHTTPMethods,
	)
}
