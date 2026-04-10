# Rate Limit Headers

Reference for all rate limit headers returned by the API.

## Headers Overview

Every response from the Rate Limiter API includes rate limit information in HTTP headers. These headers help clients understand their current quota and when it will reset.

## Standard Headers

### X-RateLimit-Limit

The maximum number of requests allowed in the current time window.

**Example**

```http
X-RateLimit-Limit: 100
```

**Type**: Integer

**Notes**
- This is the configured limit for the current request
- May vary per endpoint or client tier

### X-RateLimit-Remaining

The number of requests remaining in the current time window.

**Example**

```http
X-RateLimit-Remaining: 99
```

**Type**: Integer

**Notes**
- Decrements with each successful request
- Returns to limit when window resets
- Can be negative if burst capacity exceeded

### X-RateLimit-Reset

Unix timestamp when the current time window resets.

**Example**

```http
X-RateLimit-Reset: 1712894400
```

**Type**: Integer (Unix timestamp)

**Notes**
- Always in UTC
- Same value for all requests in the same window
- Use to calculate remaining time

### X-RateLimit-Reset-After

Seconds until the window resets.

**Example**

```http
X-RateLimit-Reset-After: 45
```

**Type**: Integer (seconds)

**Notes**
- Calculated from current time to reset time
- Easier to use than raw timestamp
- Can be 0 if reset time has passed

## Error Headers

### Retry-After

Seconds until the client can retry the request. Only sent when rate limited.

**Example**

```http
Retry-After: 30
```

**Type**: Integer (seconds)

**Status Code**: 429

**Notes**
- Sent only when `allowed: false`
- Client should wait before retrying
- Implement exponential backoff for better behavior

## Complete Header Examples

### Successful Request (200 OK)

```http
HTTP/1.1 200 OK
Content-Type: application/json
X-RateLimit-Limit: 100
X-RateLimit-Remaining: 99
X-RateLimit-Reset: 1712894400
X-RateLimit-Reset-After: 45

{
  "allowed": true,
  "remaining": 99,
  "reset": 1712894400,
  "retry_after": 0,
  "limit": 100,
  "window": 60
}
```

### Rate Limited (429 Too Many Requests)

```http
HTTP/1.1 429 Too Many Requests
Content-Type: application/json
X-RateLimit-Limit: 100
X-RateLimit-Remaining: 0
X-RateLimit-Reset: 1712894400
X-RateLimit-Reset-After: 30
Retry-After: 30

{
  "allowed": false,
  "remaining": 0,
  "reset": 1712894400,
  "retry_after": 30,
  "limit": 100,
  "window": 60
}
```

### Last Request in Window

```http
HTTP/1.1 200 OK
Content-Type: application/json
X-RateLimit-Limit: 100
X-RateLimit-Remaining: 1
X-RateLimit-Reset: 1712894400
X-RateLimit-Reset-After: 2

{
  "allowed": true,
  "remaining": 1,
  "reset": 1712894400,
  "retry_after": 0,
  "limit": 100,
  "window": 60
}
```

## Implementation Examples

### JavaScript / Node.js

```javascript
class RateLimiterClient {
  async checkLimit(key, limit, window) {
    const response = await fetch('/v1/check', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ key, limit, window })
    });

    const headers = {
      limit: parseInt(response.headers.get('X-RateLimit-Limit')),
      remaining: parseInt(response.headers.get('X-RateLimit-Remaining')),
      reset: parseInt(response.headers.get('X-RateLimit-Reset')),
      resetAfter: parseInt(response.headers.get('X-RateLimit-Reset-After')),
      retryAfter: parseInt(response.headers.get('Retry-After') || '0')
    };

    if (!response.ok) {
      console.log(`Rate limited. Wait ${headers.retryAfter}s`);
      await sleep(headers.retryAfter * 1000);
      return this.checkLimit(key, limit, window);
    }

    console.log(`Remaining: ${headers.remaining}/${headers.limit}`);
    return headers;
  }
}
```

### Python

```python
import requests
import time

class RateLimiterClient:
    def check_limit(self, key: str, limit: int, window: int):
        while True:
            response = requests.post(
                '/v1/check',
                json={'key': key, 'limit': limit, 'window': window}
            )

            headers = {
                'limit': int(response.headers.get('X-RateLimit-Limit', 0)),
                'remaining': int(response.headers.get('X-RateLimit-Remaining', 0)),
                'reset': int(response.headers.get('X-RateLimit-Reset', 0)),
                'reset_after': int(response.headers.get('X-RateLimit-Reset-After', 0)),
                'retry_after': int(response.headers.get('Retry-After', 0))
            }

            if response.status_code == 429:
                print(f"Rate limited. Waiting {headers['retry_after']}s")
                time.sleep(headers['retry_after'])
                continue

            print(f"Remaining: {headers['remaining']}/{headers['limit']}")
            return headers
```

### Go

```go
type RateLimitHeaders struct {
    Limit      int
    Remaining  int
    Reset      int64
    ResetAfter int
    RetryAfter int
}

func (c *Client) CheckLimit(ctx context.Context, key string, limit, window int) (*RateLimitHeaders, error) {
    for {
        resp, err := c.client.Post("/v1/check", ...)
        if err != nil {
            return nil, err
        }

        headers := RateLimitHeaders{
            Limit:      mustParseInt(resp.Header.Get("X-RateLimit-Limit")),
            Remaining:  mustParseInt(resp.Header.Get("X-RateLimit-Remaining")),
            Reset:      mustParseInt64(resp.Header.Get("X-RateLimit-Reset")),
            ResetAfter: mustParseInt(resp.Header.Get("X-RateLimit-Reset-After")),
            RetryAfter: mustParseInt(resp.Header.Get("Retry-After")),
        }

        if resp.StatusCode == 429 {
            fmt.Printf("Rate limited. Waiting %ds\n", headers.RetryAfter)
            time.Sleep(time.Duration(headers.RetryAfter) * time.Second)
            continue
        }

        fmt.Printf("Remaining: %d/%d\n", headers.Remaining, headers.Limit)
        return &headers, nil
    }
}
```

### Java

```java
public class RateLimiterClient {
    public RateLimitHeaders checkLimit(String key, int limit, int window) throws InterruptedException {
        while (true) {
            HttpResponse<String> response = httpClient.send(
                HttpRequest.newBuilder()
                    .uri(URI.create("/v1/check"))
                    .header("Content-Type", "application/json")
                    .POST(HttpRequest.BodyPublishers.ofString(
                        String.format("{\"key\":\"%s\",\"limit\":%d,\"window\":%d}", key, limit, window)
                    ))
                    .build(),
                HttpResponse.BodyHandlers.ofString()
            );

            RateLimitHeaders headers = new RateLimitHeaders();
            headers.setLimit(Integer.parseInt(response.headers().firstValue("X-RateLimit-Limit").orElse("0")));
            headers.setRemaining(Integer.parseInt(response.headers().firstValue("X-RateLimit-Remaining").orElse("0")));
            headers.setReset(Long.parseLong(response.headers().firstValue("X-RateLimit-Reset").orElse("0")));
            headers.setResetAfter(Integer.parseInt(response.headers().firstValue("X-RateLimit-Reset-After").orElse("0")));
            headers.setRetryAfter(Integer.parseInt(response.headers().firstValue("Retry-After").orElse("0")));

            if (response.statusCode() == 429) {
                System.out.printf("Rate limited. Waiting %ds%n", headers.getRetryAfter());
                Thread.sleep(headers.getRetryAfter() * 1000L);
                continue;
            }

            System.out.printf("Remaining: %d/%d%n", headers.getRemaining(), headers.getLimit());
            return headers;
        }
    }
}
```

## Header Parsing Utilities

### JavaScript Utility

```javascript
function parseRateLimitHeaders(response) {
  return {
    limit: parseInt(response.headers.get('X-RateLimit-Limit') || '0'),
    remaining: parseInt(response.headers.get('X-RateLimit-Remaining') || '0'),
    reset: parseInt(response.headers.get('X-RateLimit-Reset') || '0'),
    resetAfter: parseInt(response.headers.get('X-RateLimit-Reset-After') || '0'),
    retryAfter: parseInt(response.headers.get('Retry-After') || '0'),
    resetDate: new Date(parseInt(response.headers.get('X-RateLimit-Reset') || '0') * 1000)
  };
}
```

### Python Utility

```python
from datetime import datetime

def parse_rate_limit_headers(response):
    return {
        'limit': int(response.headers.get('X-RateLimit-Limit', 0)),
        'remaining': int(response.headers.get('X-RateLimit-Remaining', 0)),
        'reset': int(response.headers.get('X-RateLimit-Reset', 0)),
        'reset_after': int(response.headers.get('X-RateLimit-Reset-After', 0)),
        'retry_after': int(response.headers.get('Retry-After', 0)),
        'reset_date': datetime.fromtimestamp(
            int(response.headers.get('X-RateLimit-Reset', 0))
        )
    }
```

## Best Practices

### 1. Always Check Headers

```javascript
// ✅ Good - Check headers
const response = await fetch('/api');
const remaining = parseInt(response.headers.get('X-RateLimit-Remaining'));

if (remaining < 5) {
  console.warn('Running low on quota');
}

// ❌ Bad - Ignore headers
await fetch('/api'); // No quota tracking
```

### 2. Implement Graceful Degradation

```javascript
if (remaining === 0) {
  // Show cached data
  return getCachedData();
} else if (remaining < 5) {
  // Prefetch data
  prefetchData();
}
```

### 3. Use Retry-After Respectfully

```javascript
if (response.status === 429) {
  const retryAfter = parseInt(response.headers.get('Retry-After'));
  // Don't retry immediately - respect the server
  await sleep(retryAfter * 1000);
}
```

### 4. Log Rate Limit Events

```javascript
if (remaining === 0 || remaining < limit * 0.1) {
  logger.warn('Rate limit warning', {
    limit,
    remaining,
    resetDate: new Date(reset * 1000)
  });
}
```

## Troubleshooting

### Headers Missing

If headers are missing:
- Check CORS configuration
- Verify reverse proxy settings
- Ensure API gateway forwards headers

### Inconsistent Values

If values don't match response body:
- Ensure client middleware not stripping headers
- Check for caching layers
- Verify load balancer configuration

### Reset Time Issues

If reset time seems wrong:
- Verify server timezone is UTC
- Check NTP synchronization
- Validate window calculation

## Related Documentation

- [API Overview](overview.md)
- [Error Codes](errors.md)
- [Usage Examples](examples.md)
