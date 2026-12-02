package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"kanban/internal/utils"
)

type rateVisitor struct {
	hits  int
	reset time.Time
}

// rateLimiter is a fixed-window counter keyed by client IP. A fixed window is
// deliberately simple: the goal is to stop credential stuffing, not to shape
// traffic precisely.
type rateLimiter struct {
	mu       sync.Mutex
	limit    int
	window   time.Duration
	now      func() time.Time
	visitors map[string]*rateVisitor
}

func newRateLimiter(limit int, window time.Duration, now func() time.Time) *rateLimiter {
	return &rateLimiter{
		limit:    limit,
		window:   window,
		now:      now,
		visitors: make(map[string]*rateVisitor),
	}
}

// allow reports whether the key may proceed and, when blocked, how long the
// caller should wait before retrying. Expired entries are swept lazily so the
// map cannot grow without bound on a long running server.
func (l *rateLimiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if len(l.visitors) > 1024 {
		for k, v := range l.visitors {
			if now.After(v.reset) {
				delete(l.visitors, k)
			}
		}
	}

	v, ok := l.visitors[key]
	if !ok || now.After(v.reset) {
		l.visitors[key] = &rateVisitor{hits: 1, reset: now.Add(l.window)}
		return true, 0
	}
	if v.hits >= l.limit {
		return false, v.reset.Sub(now)
	}
	v.hits++
	return true, 0
}

// RateLimit rejects requests beyond `limit` per `window` for one client IP with
// 429 and a Retry-After header. It relies on gin's ClientIP, so trusted proxies
// must be configured (see routes.New) for the key to be meaningful behind one.
func RateLimit(limit int, window time.Duration) gin.HandlerFunc {
	limiter := newRateLimiter(limit, window, time.Now)
	return func(c *gin.Context) {
		ok, retryAfter := limiter.allow(c.ClientIP())
		if !ok {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			c.Header("Retry-After", strconv.Itoa(seconds))
			utils.Fail(c, http.StatusTooManyRequests, "too many requests, please slow down")
			c.Abort()
			return
		}
		c.Next()
	}
}
