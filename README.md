# Distributed Rate Limiter

A production-ready, distributed rate limiting service built in Go with Redis backend. Supports multiple algorithms (Token Bucket, Sliding Window, Fixed Window), real-time configuration, and comprehensive monitoring.

## Features

### Core Rate Limiting
- **Token Bucket Algorithm** - Default algorithm with burst capacity
- **Sliding Window Log** - Precise rate limiting for strict limits
- **Fixed Window Counter** - High-performance, simple rate limiting

### Infrastructure
- **Redis Storage** - Distributed state with connection pooling
- **Circuit Breaker** - Automatic failover on Redis failures
- **Graceful Degradation** - In-memory fallback when Redis unavailable
- **Cluster Support** - Redis cluster ready for horizontal scaling

### API Integration
- **HTTP Middleware** - Gin framework compatible
- **gRPC Interceptor** - Unary and streaming support
- **Admin API** - Policy management and client assignments
- **Response Headers** - X-RateLimit-* and Retry-After headers

### Operations
- **Prometheus Metrics** - Built-in metrics exposition
- **Structured Logging** - Zap-based JSON logging
- **Health Checks** - Ready for Kubernetes probes
- **Dynamic Configuration** - YAML config with environment overrides

## Quick Start

### Using Docker Compose

```bash
# Start Redis and rate limiter
docker-compose up -d

# Check health
curl http://localhost:8080/v1/health

# Test rate limiting
curl -X POST http://localhost:8080/v1/check \
  -H "Content-Type: application/json" \
  -d '{"client_id":"test-123","policy_id":"default"}'
```

### Using Docker

```bash
# Build image
docker build -t rate-limiter:latest .

# Run with Redis
docker run -d --name redis redis:7-alpine
docker run -d --name rate-limiter \
  -p 8080:8080 \
  -e REDIS_ADDRS=redis:6379 \
  --link redis \
  rate-limiter:latest
```

### Building from Source

```bash
# Install dependencies
go mod download

# Run tests
make test

# Build binary
make build

# Run server
./bin/rate-limiter
```

## Configuration

Configuration is managed via YAML file with environment variable overrides.

### Example Configuration

```yaml
server:
  host: "0.0.0.0"
  port: 8080

redis:
  addrs:
    - "localhost:6379"
  password: ""
  db: 0
  pool_size: 50

limiter:
  default_algorithm: "token_bucket"
  default_capacity: 100
  default_rate: 10.0
  fallback_to_memory: true
  check_timeout: 200ms

logging:
  level: "info"
  format: "json"
```

### Environment Variables

- `REDIS_ADDRS` - Redis addresses (comma-separated)
- `REDIS_PASSWORD` - Redis password
- `REDIS_DB` - Redis database number
- `SERVER_HOST` - Server bind address
- `SERVER_PORT` - Server port
- `LOG_LEVEL` - Log level (debug, info, warn, error)

## API Usage

### Rate Limit Check

```bash
curl -X POST http://localhost:8080/v1/check \
  -H "Content-Type: application/json" \
  -d '{
    "client_id": "api-key-123",
    "policy_id": "standard",
    "context": {
      "resource_type": "write"
    }
  }'
```

**Response (Allowed):**
```json
{
  "allowed": true,
  "tokens_remaining": 85,
  "tokens_capacity": 100,
  "reset_at": 1712808000,
  "retry_after": 0,
  "policy_id": "standard",
  "algorithm": "token_bucket"
}
```

**Response (Denied):**
```json
{
  "allowed": false,
  "tokens_remaining": 0,
  "tokens_capacity": 100,
  "reset_at": 1712808000,
  "retry_after": 45,
  "policy_id": "standard",
  "algorithm": "token_bucket"
}
```

### Create Policy

```bash
curl -X POST http://localhost:8080/v1/admin/policies \
  -H "Content-Type: application/json" \
  -H "X-API-Key: admin-key-dev" \
  -d '{
    "policy_id": "premium-api",
    "name": "Premium API Rate Limit",
    "description": "1000 requests per minute with burst",
    "algorithm": "token_bucket",
    "capacity": 1000,
    "rate": 16.67",
    "burst_capacity": 100,
    "priority": 100,
    "enabled": true
  }'
```

### Assign Policies to Client

```bash
curl -X PUT http://localhost:8080/v1/admin/clients/api-key-123/policies \
  -H "Content-Type: application/json" \
  -H "X-API-Key: admin-key-dev" \
  -d '{
    "policy_ids": ["premium-api", "strict-ops"]
  }'
```

## Middleware Integration

### Gin HTTP Middleware

```go
import (
    "github.com/gin-gonic/gin"
    "github.com/company/rate-limiter/pkg/middleware"
)

func main() {
    router := gin.New()

    // Create rate limiting middleware
    rateLimit := middleware.New(limiter, &middleware.Config{
        DefaultPolicyID: "default",
        TrustProxy:     true,
        ExcludePaths:   []string{"/health", "/metrics"},
    })

    // Apply to routes
    router.GET("/api/data", rateLimit.Handler(), apiHandler)
}
```

### gRPC Interceptor

```go
import (
    "google.golang.org/grpc"
    "github.com/company/rate-limiter/pkg/middleware"
)

func main() {
    // Create gRPC interceptor
    grpcRateLimit := middleware.NewGRPC(limiter, &middleware.GRPCConfig{
        DefaultPolicyID: "default",
        ExposeMetrics:   true,
    })

    // Create server with interceptors
    server := grpc.NewServer(
        grpc.UnaryInterceptor(grpcRateLimit.UnaryInterceptor()),
        grpc.StreamInterceptor(grpcRateLimit.StreamInterceptor()),
    )
}
```

## Metrics

Prometheus metrics are exposed at `/metrics`:

```
rate_limit_requests_total{client_id="api_123",policy_id="standard",decision="allowed"} 12345
rate_limit_decisions{client_id="api_123",policy_id="standard",decision="allowed"} 12000
rate_limit_decisions{client_id="api_123",policy_id="standard",decision="denied"} 345
rate_limit_tokens_remaining{client_id="api_123",policy_id="standard"} 85
rate_limit_latency_seconds_bucket{operation="check",le="0.005"} 9500
rate_limit_latency_seconds_sum{operation="check"} 45.5
rate_limit_latency_seconds_count{operation="check"} 10000
rate_limit_errors_total{error_type="redis_error",operation="check"} 5
```

## Algorithm Comparison

| Algorithm | Accuracy | Memory | Latency | Burst Handling | Use Case |
|-----------|----------|--------|---------|---------------|----------|
| Token Bucket | High | O(1) | O(1) | Built-in | APIs, general use |
| Sliding Window | Very High | O(n) | O(log n) | None | Strict limits |
| Fixed Window | Medium | O(1) | O(1) | Boundary spikes | High volume |

## Testing

```bash
# Run all tests
make test

# Run specific test
go test -v ./pkg/limiter -run TestTokenBucketAlgorithm

# Run with coverage
go test -cover ./...

# Run benchmarks
go test -bench=. ./pkg/limiter
```

## Performance

Target performance characteristics:
- **Rate Check Latency**: < 5ms (P95), < 20ms (P99)
- **Redis Operation Latency**: < 2ms (P95), < 10ms (P99)
- **Throughput**: 10K req/sec (P95), 100K req/sec (P99)
- **Memory Usage**: < 100MB per instance

## Deployment

### Kubernetes

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: rate-limiter
spec:
  replicas: 3
  selector:
    matchLabels:
      app: rate-limiter
  template:
    metadata:
      labels:
        app: rate-limiter
    spec:
      containers:
      - name: rate-limiter
        image: rate-limiter:latest
        ports:
        - containerPort: 8080
        env:
        - name: REDIS_ADDRS
          value: "redis-service:6379"
        livenessProbe:
          httpGet:
            path: /v1/health
            port: 8080
          initialDelaySeconds: 10
          periodSeconds: 30
        readinessProbe:
          httpGet:
            path: /v1/health
            port: 8080
          initialDelaySeconds: 5
          periodSeconds: 10
```

## License

MIT License - see LICENSE file for details.

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Run tests and ensure they pass
5. Submit a pull request

## Support

For issues and questions, please open a GitHub issue.
