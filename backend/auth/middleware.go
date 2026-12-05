package auth

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const UserIDKey = "pulsecheck.userID"

// RequireJWT rejects requests without a valid signed bearer token.
func RequireJWT(secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
			return
		}
		userID, err := Verify(parts[1], secret)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired token"})
			return
		}
		c.Set(UserIDKey, userID)
		c.Next()
	}
}

type rateWindow struct {
	start time.Time
	count int
}

// RateLimit applies a fixed-window limit per client address.
func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	var mu sync.Mutex
	clients := make(map[string]rateWindow)
	return func(c *gin.Context) {
		now := time.Now()
		key := c.ClientIP()
		mu.Lock()
		state := clients[key]
		if state.start.IsZero() && len(clients) >= 10000 {
			for address, entry := range clients {
				if now.Sub(entry.start) >= window {
					delete(clients, address)
				}
			}
			if len(clients) >= 10000 {
				mu.Unlock()
				c.Header("Retry-After", strconv.Itoa(int(window.Seconds())))
				c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "Server is busy; try again later"})
				return
			}
		}
		if state.start.IsZero() || now.Sub(state.start) >= window {
			state = rateWindow{start: now}
		}
		state.count++
		clients[key] = state
		mu.Unlock()
		if state.count > limit {
			retryAfter := int(time.Until(state.start.Add(window)).Seconds())
			if retryAfter < 1 {
				retryAfter = 1
			}
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "Too many requests; try again later"})
			return
		}
		c.Next()
	}
}
