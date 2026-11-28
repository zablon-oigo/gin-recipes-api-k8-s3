package middleware

import (
	"crypto/subtle"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func APIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		expectedKey := os.Getenv("API_KEY")
		providedKey := c.GetHeader("X-API-KEY")

		if expectedKey == "" {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "API key is not configured",
			})
			c.Abort()
			return
		}

		if providedKey == "" ||
			subtle.ConstantTimeCompare(
				[]byte(providedKey),
				[]byte(expectedKey),
			) != 1 {

			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid or missing API key",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}
