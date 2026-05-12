package delivery

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// RateLimiterMiddleware implements a Fixed-Window rate limiter using Redis.
func RateLimiterMiddleware(rdb *redis.Client, rpm int) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		minute := time.Now().Unix() / 60
		key := fmt.Sprintf("ratelimit:%s:%d", ip, minute)

		count, err := rdb.Incr(c.Request.Context(), key).Result()
		if err != nil {
			c.Next()
			return
		}
		if count == 1 {
			rdb.Expire(c.Request.Context(), key, 2*time.Minute)
		}

		if int(count) > rpm {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error":       "rate limit exceeded",
				"limit":       rpm,
				"retry_after": "60s",
			})
			c.Abort()
			return
		}

		// Add rate limit headers for transparency
		c.Header("X-RateLimit-Limit", fmt.Sprintf("%d", rpm))
		c.Header("X-RateLimit-Remaining", fmt.Sprintf("%d", rpm-int(count)))
		c.Next()
	}
}
