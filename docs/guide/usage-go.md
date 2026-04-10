# Usage Examples (Go)

Integration examples for Go applications.

## Installation

```bash
go get github.com/sdlc-team/rate-limiter-go
```

## Basic Usage

### Simple Rate Limit Check

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/sdlc-team/rate-limiter-go"
)

func main() {
    // Initialize client
    client, err := ratelimiter.New(&ratelimiter.Config{
        APIKey:    "your-api-key",
        BaseURL:   "https://api.ratelimiter.com/v1",
        RedisURL:  "redis://localhost:6379",
    })
    if err != nil {
        log.Fatal(err)
    }

    // Check rate limit
    result, err := client.Check(context.Background(), &ratelimiter.CheckRequest{
        Key:       "user:123",
        Algorithm: "token_bucket",
        Limit:     100,
        Burst:     10,
        Window:    60,
    })
    if err != nil {
        log.Fatal(err)
    }

    if result.Allowed {
        fmt.Printf("Allowed! Remaining: %d\n", result.Remaining)
    } else {
        fmt.Printf("Blocked! Retry after: %d\n", result.RetryAfter)
    }
}
```

### HTTP Middleware

```go
package main

import (
    "net/http"

    "github.com/sdlc-team/rate-limiter-go"
)

func main() {
    // Initialize rate limiter
    client, _ := ratelimiter.New(&ratelimiter.Config{
        APIKey:   "your-api-key",
        RedisURL: "redis://localhost:6379",
    })

    // Create middleware
    middleware := ratelimiter.Middleware(client, &ratelimiter.MiddlewareConfig{
        KeyFunc: func(r *http.Request) string {
            // Extract key from request
            apiKey := r.Header.Get("X-API-Key")
            if apiKey == "" {
                apiKey = r.RemoteAddr
            }
            return "user:" + apiKey
        },
        Limit:  100,
        Window: 60,
    })

    // Apply to router
    http.Handle("/api", middleware(http.HandlerFunc(handler)))

    http.ListenAndServe(":8080", nil)
}

func handler(w http.ResponseWriter, r *http.Request) {
    w.Write([]byte("Hello, World!"))
}
```

### Gin Framework Middleware

```go
package main

import (
    "github.com/gin-gonic/gin"
    "github.com/sdlc-team/rate-limiter-go"
)

func main() {
    r := gin.Default()

    // Initialize rate limiter
    client, _ := ratelimiter.New(&ratelimiter.Config{
        APIKey:   "your-api-key",
        RedisURL: "redis://localhost:6379",
    })

    // Apply middleware
    r.Use(ratelimiter.GinMiddleware(client, &ratelimiter.MiddlewareConfig{
        KeyFunc: func(c *gin.Context) string {
            apiKey := c.GetHeader("X-API-Key")
            if apiKey == "" {
                apiKey = c.ClientIP()
            }
            return "user:" + apiKey
        },
        Limit:  100,
        Window: 60,
    }))

    r.GET("/api/data", func(c *gin.Context) {
        c.JSON(200, gin.H{"data": "Hello, World!"})
    })

    r.Run(":3000")
}
```

### Echo Framework Middleware

```go
package main

import (
    "github.com/labstack/echo/v4"
    "github.com/labstack/echo/v4/middleware"
    "github.com/sdlc-team/rate-limiter-go"
)

func main() {
    e := echo.New()

    // Initialize rate limiter
    client, _ := ratelimiter.New(&ratelimiter.Config{
        APIKey:   "your-api-key",
        RedisURL: "redis://localhost:6379",
    })

    // Apply middleware
    e.Use(ratelimiter.EchoMiddleware(client, &ratelimiter.MiddlewareConfig{
        KeyFunc: func(c echo.Context) string {
            apiKey := c.Request().Header.Get("X-API-Key")
            if apiKey == "" {
                apiKey = c.RealIP()
            }
            return "user:" + apiKey
        },
        Limit:  100,
        Window: 60,
    }))

    e.GET("/api/data", func(c echo.Context) error {
        return c.JSON(200, map[string]string{"data": "Hello, World!"})
    })

    e.Logger.Fatal(e.Start(":3000"))
}
```

### Fiber Framework Middleware

```go
package main

import (
    "github.com/gofiber/fiber/v2"
    "github.com/sdlc-team/rate-limiter-go"
)

func main() {
    app := fiber.New()

    // Initialize rate limiter
    client, _ := ratelimiter.New(&ratelimiter.Config{
        APIKey:   "your-api-key",
        RedisURL: "redis://localhost:6379",
    })

    // Apply middleware
    app.Use(ratelimiter.FiberMiddleware(client, &ratelimiter.MiddlewareConfig{
        KeyFunc: func(c *fiber.Ctx) string {
            apiKey := c.Get("X-API-Key")
            if apiKey == "" {
                apiKey = c.IP()
            }
            return "user:" + apiKey
        },
        Limit:  100,
        Window: 60,
    }))

    app.Get("/api/data", func(c *fiber.Ctx) error {
        return c.JSON(fiber.Map{"data": "Hello, World!"})
    })

    app.Listen(":3000")
}
```

## Advanced Usage

### Tiered Rate Limiting

```go
package main

import (
    "net/http"
    "github.com/sdlc-team/rate-limiter-go"
)

type TierConfig struct {
    Limit  int
    Window int
    Burst  int
}

var tiers = map[string]TierConfig{
    "free":       {Limit: 100, Window: 60, Burst: 5},
    "basic":      {Limit: 1000, Window: 60, Burst: 50},
    "pro":        {Limit: 10000, Window: 60, Burst: 200},
    "enterprise": {Limit: 100000, Window: 60, Burst: 1000},
}

func TieredMiddleware(client *ratelimiter.Client) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            tier := r.Header.Get("X-Tier")
            if tier == "" {
                tier = "free"
            }

            config, exists := tiers[tier]
            if !exists {
                config = tiers["free"]
            }

            apiKey := r.Header.Get("X-API-Key")
            if apiKey == "" {
                apiKey = r.RemoteAddr
            }

            result, err := client.Check(r.Context(), &ratelimiter.CheckRequest{
                Key:       fmt.Sprintf("%s:user:%s", tier, apiKey),
                Algorithm: "token_bucket",
                Limit:     config.Limit,
                Burst:     config.Burst,
                Window:    config.Window,
            })

            if err != nil {
                // Fail open
                next.ServeHTTP(w, r)
                return
            }

            // Set headers
            w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", config.Limit))
            w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", result.Remaining))
            w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", result.Reset))

            if !result.Allowed {
                w.Header().Set("Retry-After", fmt.Sprintf("%d", result.RetryAfter))
                http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
                return
            }

            next.ServeHTTP(w, r)
        })
    }
}
```

### Endpoint-Specific Limits

```go
package main

import (
    "fmt"
    "net/http"
    "github.com/sdlc-team/rate-limiter-go"
)

type EndpointConfig struct {
    Limit  int
    Window int
}

var endpointConfigs = map[string]EndpointConfig{
    "/api/data":    {Limit: 100, Window: 60},
    "/api/upload":  {Limit: 10, Window: 60},
    "/api/search":  {Limit: 1000, Window: 60},
    "/api/admin":   {Limit: 50, Window: 60},
}

func EndpointMiddleware(client *ratelimiter.Client) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            config, exists := endpointConfigs[r.URL.Path]
            if !exists {
                config = EndpointConfig{Limit: 100, Window: 60}
            }

            apiKey := r.Header.Get("X-API-Key")
            if apiKey == "" {
                apiKey = r.RemoteAddr
            }

            key := fmt.Sprintf("endpoint:%s:user:%s", r.URL.Path, apiKey)

            result, err := client.Check(r.Context(), &ratelimiter.CheckRequest{
                Key:    key,
                Limit:  config.Limit,
                Window: config.Window,
            })

            if err != nil || result.Allowed {
                next.ServeHTTP(w, r)
                return
            }

            w.Header().Set("Retry-After", fmt.Sprintf("%d", result.RetryAfter))
            http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
        })
    }
}
```

### Sliding Window Implementation

```go
package main

import (
    "github.com/sdlc-team/rate-limiter-go"
)

func main() {
    client, _ := ratelimiter.New(&ratelimiter.Config{
        APIKey:   "your-api-key",
        RedisURL: "redis://localhost:6379",
    })

    // Use sliding window for precise tracking
    result, err := client.Check(context.Background(), &ratelimiter.CheckRequest{
        Key:       "user:123",
        Algorithm: "sliding_window",
        Limit:     100,
        Window:    60,
        Precision: 1, // 1-second precision
    })

    if err != nil {
        log.Fatal(err)
    }

    // Handle result...
}
```

### Composite Rate Limits

```go
package main

import (
    "context"
    "net/http"
    "github.com/sdlc-team/rate-limiter-go"
)

func CompositeMiddleware(client *ratelimiter.Client) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            ctx := r.Context()
            apiKey := r.Header.Get("X-API-Key")
            if apiKey == "" {
                apiKey = r.RemoteAddr
            }

            // Check multiple limits
            limits := []struct {
                Key    string
                Limit  int
                Window int
            }{
                {Key: fmt.Sprintf("user:%s", apiKey), Limit: 100, Window: 60},
                {Key: fmt.Sprintf("ip:%s", r.RemoteAddr), Limit: 1000, Window: 60},
                {Key: "global:api", Limit: 10000, Window: 60},
            }

            allowed := true
            for _, limit := range limits {
                result, err := client.Check(ctx, &ratelimiter.CheckRequest{
                    Key:    limit.Key,
                    Limit:  limit.Limit,
                    Window: limit.Window,
                })
                if err != nil {
                    continue
                }
                if !result.Allowed {
                    allowed = false
                    w.Header().Set("Retry-After", fmt.Sprintf("%d", result.RetryAfter))
                    break
                }
            }

            if !allowed {
                http.Error(w, "Rate limit exceeded", http.StatusTooManyRequests)
                return
            }

            next.ServeHTTP(w, r)
        })
    }
}
```

## Testing

### Mock Testing

```go
package main

import (
    "context"
    "testing"

    "github.com/sdlc-team/rate-limiter-go"
)

func TestRateLimit(t *testing.T) {
    // Create mock client
    mockClient := ratelimiter.NewMockClient(&ratelimiter.MockConfig{
        Allowed:   true,
        Remaining: 99,
    })

    // Use mock in tests
    result, err := mockClient.Check(context.Background(), &ratelimiter.CheckRequest{
        Key:    "test:user",
        Limit:  100,
        Window: 60,
    })

    if err != nil {
        t.Fatalf("unexpected error: %v", err)
    }

    if !result.Allowed {
        t.Error("expected request to be allowed")
    }

    if result.Remaining != 99 {
        t.Errorf("expected 99 remaining, got %d", result.Remaining)
    }
}
```

### Benchmark

```go
package main

import (
    "context"
    "testing"
    "github.com/sdlc-team/rate-limiter-go"
)

func BenchmarkRateLimit(b *testing.B) {
    client, _ := ratelimiter.New(&ratelimiter.Config{
        RedisURL: "redis://localhost:6379",
    })

    ctx := context.Background()

    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        _, _ = client.Check(ctx, &ratelimiter.CheckRequest{
            Key:    "test:user",
            Limit:  100,
            Window: 60,
        })
    }
}
```

## Configuration

### Structured Configuration

```go
package main

import (
    "os"
    "github.com/kelseyhightower/envconfig"
)

type Config struct {
    RateLimiter struct {
        APIKey  string `envconfig:"RATE_LIMITER_API_KEY" required:"true"`
        BaseURL string `envconfig:"RATE_LIMITER_BASE_URL" default:"https://api.ratelimiter.com/v1"`
    } `envconfig:"RATE_LIMITER"`

    Redis struct {
        URL string `envconfig:"REDIS_URL" required:"true"`
    } `envconfig:"REDIS"`
}

func main() {
    var cfg Config
    envconfig.Process("", &cfg)

    client, err := ratelimiter.New(&ratelimiter.Config{
        APIKey:   cfg.RateLimiter.APIKey,
        BaseURL:  cfg.RateLimiter.BaseURL,
        RedisURL: cfg.Redis.URL,
    })
    if err != nil {
        log.Fatal(err)
    }

    // Use client...
}
```

## Next Steps

- [Configuration Reference](configuration.md) - Full configuration options
- [API Reference](../api/overview.md) - API documentation
- [Deployment Guide](../ops/deployment.md) - Production deployment
