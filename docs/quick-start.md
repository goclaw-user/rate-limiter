# Quick Start Guide

Get up and running with the Rate Limiter in 5 minutes.

## Prerequisites

- Docker (or Podman)
- Redis server (version 6.0+)
- cURL or HTTP client

## Installation

### Option 1: Docker (Recommended)

```bash
# Pull the latest image
docker pull rate-limiter:1.0.0

# Run the rate limiter
docker run -d \
  --name rate-limiter \
  -p 8080:8080 \
  -e REDIS_URL=redis://host.docker.internal:6379 \
  rate-limiter:1.0.0
```

### Option 2: Binary Download

```bash
# Download the binary for your platform
wget https://github.com/sdlc-team/rate-limiter/releases/download/v1.0.0/rate-limiter-linux-amd64

# Make it executable
chmod +x rate-limiter-linux-amd64

# Run it
./rate-limiter-linux-amd64 --redis-url=redis://localhost:6379
```

### Option 3: Source (Go)

```bash
git clone https://github.com/sdlc-team/rate-limiter.git
cd rate-limiter
go run cmd/server/main.go --redis-url=redis://localhost:6379
```

## Configuration

### Minimal Configuration

```bash
# Environment variables
export REDIS_URL=redis://localhost:6379
export LISTEN_ADDR=:8080
export LOG_LEVEL=info

# Or via config file
rate-limiter --config config.yaml
```

### Example Config File

```yaml
# config.yaml
server:
  listen_addr: :8080
  timeout: 5s

redis:
  url: redis://localhost:6379
  pool_size: 100
  connection_timeout: 2s

limits:
  default:
    algorithm: token_bucket
    rate: 100
    burst: 10
    window: 60

monitoring:
  prometheus_addr: :9090
```

## First Request

### Check a Rate Limit

```bash
curl -X POST http://localhost:8080/v1/check \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-api-key" \
  -d '{
    "key": "user:123",
    "limit": 100,
    "window": 60,
    "algorithm": "token_bucket"
  }'
```

### Response

```json
{
  "allowed": true,
  "remaining": 99,
  "reset": 1712894400,
  "retry_after": 0,
  "limit": 100,
  "window": 60
}
```

### Response When Limited

```json
{
  "allowed": false,
  "remaining": 0,
  "reset": 1712894400,
  "retry_after": 30,
  "limit": 100,
  "window": 60
}
```

## Using as a Middleware

### Go (Gin Framework)

```go
package main

import (
  "github.com/gin-gonic/gin"
  "github.com/sdlc-team/rate-limiter-go"
)

func main() {
  r := gin.Default()

  // Initialize rate limiter
  rl := ratelimiter.New("redis://localhost:6379")

  // Apply middleware
  r.Use(rl.Middleware(ratelimiter.Config{
    KeyFunc: func(c *gin.Context) string {
      return c.GetHeader("X-API-Key")
    },
    Limit: 100,
    Window: 60,
  }))

  r.Run(":3000")
}
```

### Python (Flask)

```python
from flask import Flask
from ratelimiter import RateLimiter

app = Flask(__name__)

rl = RateLimiter(
    redis_url="redis://localhost:6379",
    default_limit=100,
    default_window=60
)

@app.route("/api/data")
@rl.limit(key=lambda: request.headers.get("X-API-Key"), limit=100, window=60)
def get_data():
    return {"data": "Hello, World!"}
```

### Node.js (Express)

```javascript
const express = require('express');
const { RateLimiter } = require('rate-limiter');

const app = express();

const rl = new RateLimiter({
  redisUrl: 'redis://localhost:6379',
  defaultLimit: 100,
  defaultWindow: 60
});

app.use(rl.middleware({
  getKey: (req) => req.headers['x-api-key']
}));

app.get('/api/data', (req, res) => {
  res.json({ data: 'Hello, World!' });
});

app.listen(3000);
```

## Verifying the Setup

### Health Check

```bash
curl http://localhost:8080/health
```

### Check Metrics

```bash
curl http://localhost:9090/metrics
```

### Test Rate Limiting

```bash
# Send 105 requests (100 allowed + 5 overflow)
for i in {1..105}; do
  curl -X POST http://localhost:8080/v1/check \
    -H "Content-Type: application/json" \
    -d '{"key": "test", "limit": 100, "window": 60}' \
    -o /dev/null -w "Request $i: %{http_code}\n"
done
```

Expected output: First 100 requests return `200`, last 5 return `429`.

## Next Steps

- Read the full [API Reference](api/overview.md)
- Explore [Configuration Options](guide/configuration.md)
- Learn about [Deployment](ops/deployment.md)
- Understand the [Architecture](arch/overview.md)

## Troubleshooting

### Connection Refused to Redis

```bash
# Check if Redis is running
redis-cli ping

# Should return: PONG
```

### High Latency

- Ensure Redis is in the same region as the rate limiter
- Increase `pool_size` in Redis configuration
- Enable connection pooling in your client library

### Limits Not Enforcing

- Verify the `key` parameter is unique per client
- Check logs for errors
- Ensure the algorithm matches your use case

## Getting Help

- **Documentation**: [docs.ratelimiter.com](https://docs.ratelimiter.com)
- **Issues**: [GitHub Issues](https://github.com/sdlc-team/rate-limiter/issues)
- **Discord**: [Join our Discord](https://discord.gg/ratelimiter)
