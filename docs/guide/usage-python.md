# Usage Examples (Python)

Integration examples for Python applications.

## Installation

```bash
pip install rate-limiter
```

Or using pipenv:

```bash
pipenv install rate-limiter
```

## Basic Usage

### Simple Rate Limit Check

```python
from ratelimiter import RateLimiterClient
import asyncio

async def main():
    # Initialize client
    client = RateLimiterClient(
        api_key="your-api-key",
        base_url="https://api.ratelimiter.com/v1",
        redis_url="redis://localhost:6379"
    )

    # Check rate limit
    result = await client.check(
        key="user:123",
        algorithm="token_bucket",
        limit=100,
        burst=10,
        window=60
    )

    if result.allowed:
        print(f"Allowed! Remaining: {result.remaining}")
    else:
        print(f"Blocked! Retry after: {result.retry_after}")

asyncio.run(main())
```

### Synchronous Usage

```python
from ratelimiter import RateLimiterClient

def main():
    # Initialize synchronous client
    client = RateLimiterClient(
        api_key="your-api-key",
        base_url="https://api.ratelimiter.com/v1",
        async_mode=False
    )

    # Check rate limit synchronously
    result = client.check(
        key="user:123",
        limit=100,
        window=60
    )

    if result.allowed:
        print(f"Allowed! Remaining: {result.remaining}")

if __name__ == "__main__":
    main()
```

## Flask Integration

### Flask Middleware

```python
from flask import Flask, request, jsonify
from ratelimiter import RateLimiterClient
import asyncio

app = Flask(__name__)

# Initialize rate limiter
rate_limiter = RateLimiterClient(
    api_key="your-api-key",
    base_url="https://api.ratelimiter.com/v1"
)

@app.before_request
async def rate_limit():
    # Get API key from request
    api_key = request.headers.get('X-API-Key', request.remote_addr)

    # Check rate limit
    result = await rate_limiter.check(
        key=f"user:{api_key}",
        limit=100,
        window=60
    )

    # Set headers
    response.headers['X-RateLimit-Limit'] = str(result.limit)
    response.headers['X-RateLimit-Remaining'] = str(result.remaining)
    response.headers['X-RateLimit-Reset'] = str(result.reset)

    if not result.allowed:
        return jsonify({
            "error": "Rate limit exceeded",
            "retry_after": result.retry_after
        }), 429

@app.route('/api/data')
async def get_data():
    return jsonify({"data": "Hello, World!"})

if __name__ == '__main__':
    app.run(debug=True)
```

### Flask Decorator

```python
from functools import wraps
from flask import request, jsonify
from ratelimiter import RateLimiterClient

rate_limiter = RateLimiterClient(api_key="your-api-key")

def rate_limit(limit, window):
    def decorator(f):
        @wraps(f)
        async def decorated_function(*args, **kwargs):
            api_key = request.headers.get('X-API-Key', request.remote_addr)

            result = await rate_limiter.check(
                key=f"user:{api_key}",
                limit=limit,
                window=window
            )

            if not result.allowed:
                return jsonify({
                    "error": "Rate limit exceeded",
                    "retry_after": result.retry_after
                }), 429

            return await f(*args, **kwargs)
        return decorated_function
    return decorator

@app.route('/api/data')
@rate_limit(limit=100, window=60)
async def get_data():
    return jsonify({"data": "Hello, World!"})
```

## FastAPI Integration

### FastAPI Dependency

```python
from fastapi import FastAPI, Request, HTTPException, Header
from fastapi.responses import JSONResponse
from ratelimiter import RateLimiterClient

app = FastAPI()

rate_limiter = RateLimiterClient(api_key="your-api-key")

async def rate_limit(
    request: Request,
    api_key: str = Header(default=None)
):
    """Rate limit dependency"""
    key = api_key or request.client.host

    result = await rate_limiter.check(
        key=f"user:{key}",
        limit=100,
        window=60
    )

    if not result.allowed:
        raise HTTPException(
            status_code=429,
            detail={
                "error": "Rate limit exceeded",
                "retry_after": result.retry_after
            }
        )

    return result

@app.get("/api/data", dependencies=[Depends(rate_limit)])
async def get_data():
    return {"data": "Hello, World!"}
```

### FastAPI Middleware

```python
from fastapi import FastAPI, Request, Response
from ratelimiter import RateLimiterClient

app = FastAPI()

rate_limiter = RateLimiterClient(api_key="your-api-key")

@app.middleware("http")
async def rate_limit_middleware(request: Request, call_next):
    # Skip rate limiting for health checks
    if request.url.path == "/health":
        return await call_next(request)

    api_key = request.headers.get('X-API-Key', request.client.host)

    result = await rate_limiter.check(
        key=f"user:{api_key}",
        limit=100,
        window=60
    )

    response = await call_next(request)

    # Add rate limit headers
    response.headers["X-RateLimit-Limit"] = str(result.limit)
    response.headers["X-RateLimit-Remaining"] = str(result.remaining)
    response.headers["X-RateLimit-Reset"] = str(result.reset)

    if not result.allowed:
        response.status_code = 429
        response.headers["Retry-After"] = str(result.retry_after)

    return response

@app.get("/api/data")
async def get_data():
    return {"data": "Hello, World!"}
```

## Django Integration

### Django Middleware

```python
# middleware.py
from django.http import JsonResponse
from ratelimiter import RateLimiterClient

class RateLimitMiddleware:
    def __init__(self, get_response):
        self.get_response = get_response
        self.rate_limiter = RateLimiterClient(
            api_key="your-api-key"
        )

    def __call__(self, request):
        # Skip rate limiting for admin
        if request.path.startswith('/admin/'):
            return self.get_response(request)

        # Get API key
        api_key = request.META.get('HTTP_X_API_KEY', request.META.get('REMOTE_ADDR'))

        # Check rate limit (run async in sync context)
        result = asyncio.run(self.rate_limiter.check(
            key=f"user:{api_key}",
            limit=100,
            window=60
        ))

        if not result.allowed:
            response = JsonResponse({
                "error": "Rate limit exceeded",
                "retry_after": result.retry_after
            }, status=429)
            response['Retry-After'] = str(result.retry_after)
            return response

        response = self.get_response(request)
        response['X-RateLimit-Limit'] = str(result.limit)
        response['X-RateLimit-Remaining'] = str(result.remaining)
        response['X-RateLimit-Reset'] = str(result.reset)

        return response

# settings.py
MIDDLEWARE = [
    'django.middleware.security.SecurityMiddleware',
    'django.contrib.sessions.middleware.SessionMiddleware',
    'myapp.middleware.RateLimitMiddleware',
    # ... other middleware
]
```

### Django Decorator

```python
from django.http import JsonResponse
from functools import wraps
from ratelimiter import RateLimiterClient

rate_limiter = RateLimiterClient(api_key="your-api-key")

def rate_limit(limit, window):
    def decorator(view_func):
        @wraps(view_func)
        def _wrapped_view(request, *args, **kwargs):
            api_key = request.META.get('HTTP_X_API_KEY', request.META.get('REMOTE_ADDR'))

            result = asyncio.run(rate_limiter.check(
                key=f"user:{api_key}",
                limit=limit,
                window=window
            ))

            if not result.allowed:
                return JsonResponse({
                    "error": "Rate limit exceeded",
                    "retry_after": result.retry_after
                }, status=429)

            return view_func(request, *args, **kwargs)
        return _wrapped_view
    return decorator

# views.py
from django.http import JsonResponse

@rate_limit(limit=100, window=60)
def api_data(request):
    return JsonResponse({"data": "Hello, World!"})
```

## Advanced Usage

### Tiered Rate Limiting

```python
from ratelimiter import RateLimiterClient

class TieredRateLimiter:
    TIER_CONFIGS = {
        'free': {'limit': 100, 'window': 60, 'burst': 5},
        'basic': {'limit': 1000, 'window': 60, 'burst': 50},
        'pro': {'limit': 10000, 'window': 60, 'burst': 200},
        'enterprise': {'limit': 100000, 'window': 60, 'burst': 1000}
    }

    def __init__(self, api_key):
        self.client = RateLimiterClient(api_key=api_key)

    async def check_tier(self, tier: str, user_id: str):
        config = self.TIER_CONFIGS.get(tier, self.TIER_CONFIGS['free'])

        result = await self.client.check(
            key=f"{tier}:user:{user_id}",
            limit=config['limit'],
            window=config['window'],
            burst=config['burst']
        )

        return result

# Usage
limiter = TieredRateLimiter(api_key="your-api-key")
result = await limiter.check_tier("pro", "user:123")
```

### Composite Rate Limits

```python
import asyncio

async def check_composite_limits(client, api_key, ip_address):
    """Check multiple limits in parallel"""
    limits = [
        client.check(key=f"user:{api_key}", limit=100, window=60),
        client.check(key=f"ip:{ip_address}", limit=1000, window=60),
        client.check(key="global:api", limit=10000, window=60)
    ]

    results = await asyncio.gather(*limits, return_exceptions=True)

    # All limits must pass
    for result in results:
        if isinstance(result, Exception):
            # Fail open on errors
            continue
        if not result.allowed:
            return False, result

    return True, results[0]
```

### Circuit Breaker Pattern

```python
from functools import wraps
from ratelimiter import RateLimiterClient
import time

class CircuitBreaker:
    def __init__(self, failure_threshold=5, timeout=60):
        self.failure_threshold = failure_threshold
        self.timeout = timeout
        self.failures = 0
        self.last_failure = None
        self.state = 'closed'  # closed, open, half-open

    def call(self, func):
        @wraps(func)
        async def wrapper(*args, **kwargs):
            if self.state == 'open':
                if time.time() - self.last_failure > self.timeout:
                    self.state = 'half-open'
                else:
                    raise Exception("Circuit breaker is open")

            try:
                result = await func(*args, **kwargs)
                if self.state == 'half-open':
                    self.state = 'closed'
                    self.failures = 0
                return result
            except Exception as e:
                self.failures += 1
                self.last_failure = time.time()
                if self.failures >= self.failure_threshold:
                    self.state = 'open'
                raise

        return wrapper

# Usage with rate limiter
circuit_breaker = CircuitBreaker()
client = RateLimiterClient(api_key="your-api-key")

@circuit_breaker.call
async def checked_rate_limit(key, limit, window):
    return await client.check(key=key, limit=limit, window=window)
```

## Error Handling

### Comprehensive Error Handler

```python
from ratelimiter import RateLimiterClient, RateLimitError, ConnectionError

async def safe_rate_limit(client, key, limit, window, max_retries=3):
    """Check rate limit with retry logic"""
    attempt = 0

    while attempt < max_retries:
        try:
            result = await client.check(key=key, limit=limit, window=window)
            return result

        except RateLimitError as e:
            # Rate limit exceeded - don't retry
            return e.result

        except ConnectionError as e:
            attempt += 1
            if attempt >= max_retries:
                raise

            # Exponential backoff
            wait_time = 2 ** attempt
            await asyncio.sleep(wait_time)

        except Exception as e:
            # Unexpected error
            raise

    raise Exception("Max retries exceeded")
```

## Testing

### Mock Testing with pytest

```python
import pytest
from unittest.mock import AsyncMock, patch
from ratelimiter import RateLimiterClient

@pytest.mark.asyncio
async def test_rate_limit_allowed():
    client = RateLimiterClient(api_key="test-key")

    with patch.object(client, 'check', new_callable=AsyncMock) as mock_check:
        mock_check.return_value = type('Result', (), {
            'allowed': True,
            'remaining': 99,
            'reset': 1234567890
        })()

        result = await client.check(key="test:user", limit=100, window=60)

        assert result.allowed is True
        assert result.remaining == 99
```

### Benchmark Testing

```python
import asyncio
import time
from ratelimiter import RateLimiterClient

async def benchmark_rate_limit():
    client = RateLimiterClient(api_key="test-key", redis_url="redis://localhost:6379")

    iterations = 1000
    start = time.time()

    for i in range(iterations):
        await client.check(key=f"test:{i}", limit=100, window=60)

    elapsed = time.time() - start
    print(f"Completed {iterations} checks in {elapsed:.2f}s")
    print(f"Average: {iterations/elapsed:.2f} req/s")

asyncio.run(benchmark_rate_limit())
```

## Configuration

### Environment Variables

```python
import os
from dotenv import load_dotenv

load_dotenv()

class Config:
    RATE_LIMITER_API_KEY = os.getenv("RATE_LIMITER_API_KEY")
    RATE_LIMITER_BASE_URL = os.getenv("RATE_LIMITER_BASE_URL", "https://api.ratelimiter.com/v1")
    RATE_LIMITER_DEFAULT_LIMIT = int(os.getenv("RATE_LIMITER_DEFAULT_LIMIT", "100"))
    RATE_LIMITER_DEFAULT_WINDOW = int(os.getenv("RATE_LIMITER_DEFAULT_WINDOW", "60"))

# Usage
config = Config()
client = RateLimiterClient(
    api_key=config.RATE_LIMITER_API_KEY,
    base_url=config.RATE_LIMITER_BASE_URL
)
```

## Next Steps

- [Configuration Reference](configuration.md) - Full configuration options
- [API Reference](../api/overview.md) - API documentation
- [Deployment Guide](../ops/deployment.md) - Production deployment
