# API Usage Examples

Practical examples of using the Rate Limiter API in various scenarios.

## Basic Usage

### Simple Rate Limit Check

```bash
curl -X POST https://api.ratelimiter.com/v1/check \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "key": "user:123",
    "limit": 100,
    "window": 60
  }'
```

**Response**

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

### Different Algorithms

#### Token Bucket (Default)

```bash
curl -X POST https://api.ratelimiter.com/v1/check \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "key": "user:123",
    "algorithm": "token_bucket",
    "limit": 100,
    "burst": 10,
    "window": 60
  }'
```

Allows bursts of up to 10 requests, while maintaining 100 requests per minute.

#### Leaky Bucket

```bash
curl -X POST https://api.ratelimiter.com/v1/check \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "key": "user:123",
    "algorithm": "leaky_bucket",
    "limit": 100,
    "window": 60
  }'
```

Smooths out traffic - no bursts allowed.

#### Sliding Window

```bash
curl -X POST https://api.ratelimiter.com/v1/check \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "key": "user:123",
    "algorithm": "sliding_window",
    "limit": 100,
    "window": 60
  }'
```

More accurate tracking with rolling time windows.

#### Fixed Window

```bash
curl -X POST https://api.ratelimiter.com/v1/check \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "key": "user:123",
    "algorithm": "fixed_window",
    "limit": 100,
    "window": 60
  }'
```

Simple reset at fixed intervals (e.g., every minute on the minute).

## Advanced Scenarios

### Multiple Limits (Composite)

Check multiple limits in parallel:

```bash
# Check per-user limit
curl -X POST https://api.ratelimiter.com/v1/check \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{"key": "user:123", "limit": 100, "window": 60}' &

# Check per-IP limit
curl -X POST https://api.ratelimiter.com/v1/check \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{"key": "ip:192.168.1.1", "limit": 1000, "window": 60}' &

# Check global limit
curl -X POST https://api.ratelimiter.com/v1/check \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{"key": "global:api", "limit": 10000, "window": 60}' &

wait
```

### Tiered Rate Limiting

Different limits for different user tiers:

```javascript
const tiers = {
  free: { limit: 100, window: 60 },
  basic: { limit: 1000, window: 60 },
  pro: { limit: 10000, window: 60 },
  enterprise: { limit: 100000, window: 60 }
};

async function checkTierRateLimit(userId, tier) {
  const config = tiers[tier] || tiers.free;
  const response = await fetch('/v1/check', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      key: `user:${userId}`,
      limit: config.limit,
      window: config.window
    })
  });

  return await response.json();
}
```

### Endpoint-Specific Limits

Different limits for different API endpoints:

```javascript
const endpointLimits = {
  '/api/data': { limit: 100, window: 60 },
  '/api/upload': { limit: 10, window: 60 },
  '/api/search': { limit: 1000, window: 60 },
  '/api/admin': { limit: 50, window: 60 }
};

async function checkEndpointRateLimit(userId, endpoint) {
  const config = endpointLimits[endpoint] || { limit: 100, window: 60 };
  const key = `${endpoint}:${userId}`;

  return await checkLimit(key, config.limit, config.window);
}
```

## Integration Examples

### Express.js Middleware

```javascript
const express = require('express');
const fetch = require('node-fetch');

const app = express();

app.use(express.json());

// Rate limiter middleware
const rateLimiterMiddleware = async (req, res, next) => {
  const apiKey = req.headers['x-api-key'] || 'anonymous';
  const key = `user:${apiKey}`;

  try {
    const response = await fetch('https://api.ratelimiter.com/v1/check', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-API-Key': process.env.RATE_LIMITER_API_KEY
      },
      body: JSON.stringify({
        key,
        limit: 100,
        window: 60,
        algorithm: 'token_bucket'
      })
    });

    const data = await response.json();

    // Forward rate limit headers
    res.set('X-RateLimit-Limit', data.limit);
    res.set('X-RateLimit-Remaining', data.remaining);
    res.set('X-RateLimit-Reset', data.reset);
    res.set('X-RateLimit-Reset-After', Math.floor((data.reset - Date.now() / 1000)));

    if (!data.allowed) {
      return res.status(429).json({
        error: 'Rate limit exceeded',
        retry_after: data.retry_after
      });
    }

    next();
  } catch (error) {
    console.error('Rate limiter error:', error);
    // Fail open - allow request if rate limiter is down
    next();
  }
};

// Apply to protected routes
app.use('/api', rateLimiterMiddleware);

app.get('/api/data', (req, res) => {
  res.json({ data: 'Hello, World!' });
});

app.listen(3000, () => {
  console.log('Server running on port 3000');
});
```

### Fastify Plugin

```javascript
const fp = require('fastify-plugin');
const fetch = require('node-fetch');

async function rateLimiterPlugin(fastify, options) {
  fastify.decorate('rateLimiter', async (key, limit, window) => {
    const response = await fetch('https://api.ratelimiter.com/v1/check', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-API-Key': options.apiKey
      },
      body: JSON.stringify({ key, limit, window })
    });

    return await response.json();
  });

  fastify.addHook('onRequest', async (request, reply) => {
    const apiKey = request.headers['x-api-key'] || 'anonymous';
    const key = `user:${apiKey}`;

    const result = await request.server.rateLimiter(key, options.limit, options.window);

    reply.header('X-RateLimit-Limit', result.limit);
    reply.header('X-RateLimit-Remaining', result.remaining);
    reply.header('X-RateLimit-Reset', result.reset);

    if (!result.allowed) {
      return reply.code(429).send({
        error: 'Rate limit exceeded',
        retry_after: result.retry_after
      });
    }
  });
}

module.exports = fp(rateLimiterPlugin, {
  name: 'rate-limiter'
});

// Usage
const fastify = require('fastify')();

fastify.register(rateLimiterPlugin, {
  apiKey: process.env.RATE_LIMITER_API_KEY,
  limit: 100,
  window: 60
});

fastify.get('/api/data', async (request, reply) => {
  return { data: 'Hello, World!' };
});
```

### Go Middleware

```go
package main

import (
    "bytes"
    "encoding/json"
    "fmt"
    "net/http"
    "strconv"
)

type RateLimitCheckRequest struct {
    Key       string `json:"key"`
    Limit     int    `json:"limit"`
    Window    int    `json:"window"`
    Algorithm string `json:"algorithm,omitempty"`
}

type RateLimitCheckResponse struct {
    Allowed   bool `json:"allowed"`
    Remaining int  `json:"remaining"`
    Reset     int64 `json:"reset"`
    RetryAfter int `json:"retry_after"`
    Limit     int  `json:"limit"`
    Window    int  `json:"window"`
}

func RateLimitMiddleware(apiKey string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            userKey := r.Header.Get("X-API-Key")
            if userKey == "" {
                userKey = r.RemoteAddr
            }

            reqBody, _ := json.Marshal(RateLimitCheckRequest{
                Key:       fmt.Sprintf("user:%s", userKey),
                Limit:     100,
                Window:    60,
                Algorithm: "token_bucket",
            })

            resp, err := http.Post(
                "https://api.ratelimiter.com/v1/check",
                "application/json",
                bytes.NewBuffer(reqBody),
            )
            if err != nil {
                // Fail open
                next.ServeHTTP(w, r)
                return
            }
            defer resp.Body.Close()

            var result RateLimitCheckResponse
            json.NewDecoder(resp.Body).Decode(&result)

            w.Header().Set("X-RateLimit-Limit", strconv.Itoa(result.Limit))
            w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(result.Remaining))
            w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(result.Reset, 10))

            if !result.Allowed {
                w.Header().Set("Retry-After", strconv.Itoa(result.RetryAfter))
                w.WriteHeader(http.StatusTooManyRequests)
                json.NewEncoder(w).Encode(map[string]interface{}{
                    "error":       "Rate limit exceeded",
                    "retry_after": result.RetryAfter,
                })
                return
            }

            next.ServeHTTP(w, r)
        })
    }
}

func main() {
    http.Handle("/api", RateLimitMiddleware("your-api-key")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(map[string]string{"data": "Hello, World!"})
    })))

    fmt.Println("Server running on :8080")
    http.ListenAndServe(":8080", nil)
}
```

## Testing Examples

### Load Testing with curl

```bash
#!/bin/bash

# Simulate 150 requests (100 allowed, 50 blocked)
for i in {1..150}; do
  response=$(curl -s -w "\nHTTP_CODE:%{http_code}" \
    -X POST https://api.ratelimiter.com/v1/check \
    -H "Content-Type: application/json" \
    -H "X-API-Key: your-api-key" \
    -d '{
      "key": "user:123",
      "limit": 100,
      "window": 60
    }')

  http_code=$(echo "$response" | grep "HTTP_CODE:" | cut -d: -f2)
  allowed=$(echo "$response" | grep '"allowed":' | cut -d: -f2 | tr -d ' ,')

  if [ "$http_code" = "200" ]; then
    echo "Request $i: Allowed (200)"
  else
    echo "Request $i: Blocked ($http_code)"
  fi

  sleep 0.01
done
```

### Load Testing with Apache Bench

```bash
# Install ab
# Ubuntu/Debian: sudo apt-get install apache2-utils
# macOS: brew install httpd

# Run 1000 requests with 10 concurrent connections
ab -n 1000 -c 10 \
  -T 'application/json' \
  -p request.json \
  -H 'X-API-Key: your-api-key' \
  https://api.ratelimiter.com/v1/check

# request.json content:
# {"key":"user:123","limit":100,"window":60}
```

### Load Testing with wrk

```bash
# Install wrk
# macOS: brew install wrk
# Linux: https://github.com/wg/wrk

# Create lua script for POST request
cat > post.lua << 'EOF'
wrk.method = "POST"
wrk.body   = '{"key":"user:123","limit":100,"window":60}'
wrk.headers["Content-Type"] = "application/json"
wrk.headers["X-API-Key"] = "your-api-key"
EOF

# Run benchmark: 10 threads, 100 connections, 30 seconds
wrk -t10 -c100 -d30s -s post.lua https://api.ratelimiter.com/v1/check
```

## Configuration Management Examples

### Creating Rules Programmatically

```javascript
const rules = [
  {
    id: 'rule-free-tier',
    name: 'Free Tier Limit',
    key_pattern: 'user:free:*',
    algorithm: 'token_bucket',
    limit: 100,
    burst: 10,
    window: 60,
    priority: 10
  },
  {
    id: 'rule-basic-tier',
    name: 'Basic Tier Limit',
    key_pattern: 'user:basic:*',
    algorithm: 'token_bucket',
    limit: 1000,
    burst: 50,
    window: 60,
    priority: 20
  },
  {
    id: 'rule-pro-tier',
    name: 'Pro Tier Limit',
    key_pattern: 'user:pro:*',
    algorithm: 'token_bucket',
    limit: 10000,
    burst: 200,
    window: 60,
    priority: 30
  }
];

async function createRules() {
  for (const rule of rules) {
    const response = await fetch('https://api.ratelimiter.com/v1/rules', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-API-Key': process.env.RATE_LIMITER_ADMIN_KEY
      },
      body: JSON.stringify(rule)
    });

    if (response.ok) {
      console.log(`Created rule: ${rule.id}`);
    } else {
      console.error(`Failed to create rule: ${rule.id}`);
    }
  }
}

createRules();
```

## Error Handling Examples

### Comprehensive Error Handler

```javascript
class RateLimiterClient {
  constructor(apiKey) {
    this.apiKey = apiKey;
    this.baseUrl = 'https://api.ratelimiter.com/v1';
  }

  async checkLimit(key, limit, window, retries = 3) {
    let attempt = 0;

    while (attempt < retries) {
      try {
        const response = await fetch(`${this.baseUrl}/check`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'X-API-Key': this.apiKey
          },
          body: JSON.stringify({ key, limit, window })
        });

        const data = await response.json();

        if (response.status === 429) {
          // Rate limited - wait and retry
          const waitTime = data.retry_after || 1;
          console.log(`Rate limited. Waiting ${waitTime}s...`);
          await this.sleep(waitTime * 1000);
          attempt++;
          continue;
        }

        if (response.status >= 500) {
          // Server error - retry with backoff
          const backoff = Math.pow(2, attempt) * 1000;
          console.log(`Server error. Retrying in ${backoff}ms...`);
          await this.sleep(backoff);
          attempt++;
          continue;
        }

        if (!response.ok) {
          // Client error - don't retry
          throw new Error(`Rate limiter error: ${data.error.code} - ${data.error.message}`);
        }

        return data;
      } catch (error) {
        if (attempt === retries - 1) {
          throw error;
        }

        const backoff = Math.pow(2, attempt) * 1000;
        console.log(`Request failed. Retrying in ${backoff}ms...`, error.message);
        await this.sleep(backoff);
        attempt++;
      }
    }

    throw new Error('Max retries exceeded');
  }

  sleep(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
  }
}

// Usage
const client = new RateLimiterClient('your-api-key');

async function makeRequest() {
  try {
    const result = await client.checkLimit('user:123', 100, 60);

    if (!result.allowed) {
      console.log('Rate limit exceeded');
      return;
    }

    console.log(`Requests remaining: ${result.remaining}`);
    // Make your API call here
  } catch (error) {
    console.error('Error:', error.message);
    // Handle error appropriately
  }
}
```

## Related Documentation

- [API Overview](overview.md)
- [Endpoint Reference](endpoints.md)
- [Error Codes](errors.md)
- [Rate Limit Headers](headers.md)
