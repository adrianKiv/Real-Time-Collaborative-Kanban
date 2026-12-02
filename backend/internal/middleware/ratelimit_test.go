package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestRateLimiterBlocksAfterLimit(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	limiter := newRateLimiter(2, time.Minute, func() time.Time { return now })

	for i := 0; i < 2; i++ {
		if ok, _ := limiter.allow("1.2.3.4"); !ok {
			t.Fatalf("request %d blocked, want allowed", i+1)
		}
	}

	ok, retryAfter := limiter.allow("1.2.3.4")
	if ok {
		t.Fatal("third request allowed, want blocked")
	}
	if retryAfter <= 0 || retryAfter > time.Minute {
		t.Fatalf("retryAfter = %v, want within (0, 1m]", retryAfter)
	}

	// Other clients are unaffected.
	if ok, _ := limiter.allow("5.6.7.8"); !ok {
		t.Fatal("different client blocked, want allowed")
	}

	// The window resets.
	now = now.Add(time.Minute + time.Second)
	if ok, _ := limiter.allow("1.2.3.4"); !ok {
		t.Fatal("client still blocked after window reset")
	}
}

func TestRateLimitMiddlewareReturns429WithRetryAfter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/login", RateLimit(1, time.Minute), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": "ok"})
	})

	first := httptest.NewRecorder()
	router.ServeHTTP(first, httptest.NewRequest(http.MethodPost, "/login", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, want 200", first.Code)
	}

	second := httptest.NewRecorder()
	router.ServeHTTP(second, httptest.NewRequest(http.MethodPost, "/login", nil))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After header")
	}

	var body map[string]string
	if err := json.Unmarshal(second.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["error"] == "" {
		t.Fatalf("body = %v, want error envelope", body)
	}
}

func TestRequestIDMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestID())
	router.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": c.GetString(RequestIDKey)})
	})

	// A client supplied id is echoed back.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "abc-123")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if got := res.Header().Get("X-Request-ID"); got != "abc-123" {
		t.Fatalf("echoed id = %q, want abc-123", got)
	}

	// A hostile id is replaced with a generated one.
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "bad id\nwith newline")
	res = httptest.NewRecorder()
	router.ServeHTTP(res, req)
	got := res.Header().Get("X-Request-ID")
	if got == "" || got == "bad id\nwith newline" {
		t.Fatalf("hostile id kept: %q", got)
	}
}
