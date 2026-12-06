package middleware

import (
	"gin-recipes-api/metrics"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

func PrometheusMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {

		start := time.Now()

		c.Next()

		duration := time.Since(start).Seconds()

		route := c.FullPath()

		if route == "" {
			route = "unmatched"
		}

		method := c.Request.Method
		status := strconv.Itoa(c.Writer.Status())

		metrics.TotalRequests.WithLabelValues(
			method,
			route,
			status,
		).Inc()

		metrics.TotalHTTPMethods.WithLabelValues(
			method,
		).Inc()

		metrics.HTTPDuration.WithLabelValues(
			method,
			route,
			status,
		).Observe(duration)

	}
}
