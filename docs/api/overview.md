# API Documentation

Complete API reference for the Rate Limiter service.

## Overview

The Rate Limiter API provides a RESTful interface for rate limiting requests. It supports multiple algorithms, flexible configuration, and real-time monitoring.

## Base URL

| Environment | Base URL |
|-------------|----------|
| Production | `https://api.ratelimiter.com/v1` |
| Staging | `https://staging-api.ratelimiter.com/v1` |
| Local | `http://localhost:8080/v1` |

## Authentication

All API requests require authentication via API key:

```http
X-API-Key: your-api-key-here
```

Admin operations require an additional admin key:

```http
X-Admin-Key: your-admin-key-here
```

## Rate Limiting on the API

The Rate Limiter API itself is rate limited:

| Tier | Requests | Window |
|------|----------|--------|
| Free | 10,000 | 1 hour |
| Basic | 100,000 | 1 hour |
| Pro | 1,000,000 | 1 hour |
| Enterprise | Unlimited | - |

## Core Concepts

### Algorithms

The service supports four rate limiting algorithms:

| Algorithm | Description | Use Case |
|-----------|-------------|----------|
| **Token Bucket** | Allows bursts while maintaining average rate | APIs with burst traffic |
| **Leaky Bucket** | Smooths traffic, prevents bursts | Stable traffic patterns |
| **Fixed Window** | Simple time-based limits | Basic rate limiting |
| **Sliding Window** | More accurate tracking | Precise control required |

### Limit Scopes

Rate limits can be applied at different scopes:

- **Global**: Across all requests to the service
- **Per Client**: Based on API key, IP address, or user ID
- **Per Endpoint**: Different limits for different routes
- **Composite**: Multiple limits combined with AND/OR logic

## Response Headers

Every response includes rate limit information in headers:

| Header | Description | Example |
|--------|-------------|---------|
| `X-RateLimit-Limit` | Maximum requests per window | `100` |
| `X-RateLimit-Remaining` | Requests remaining | `99` |
| `X-RateLimit-Reset` | Unix timestamp when window resets | `1712894400` |
| `X-RateLimit-Reset-After` | Seconds until reset | `45` |
| `Retry-After` | Seconds to wait (when limited) | `30` |

## Error Handling

The API uses standard HTTP status codes and returns detailed error information:

```json
{
  "error": {
    "code": "RATE_LIMIT_EXCEEDED",
    "message": "Rate limit exceeded for user:123",
    "details": {
      "limit": 100,
      "remaining": 0,
      "reset": 1712894400
    },
    "request_id": "req-abc123"
  }
}
```

### Error Codes

| Code | Status | Description |
|------|--------|-------------|
| `INVALID_REQUEST` | 400 | Request body validation failed |
| `UNAUTHORIZED` | 401 | Missing or invalid API key |
| `FORBIDDEN` | 403 | Insufficient permissions |
| `NOT_FOUND` | 404 | Resource not found |
| `CONFLICT` | 409 | Resource already exists |
| `RATE_LIMIT_EXCEEDED` | 429 | Rate limit exceeded |
| `INTERNAL_ERROR` | 500 | Internal server error |

## Interactive API Documentation

Explore the full OpenAPI specification interactively:

- **[Redoc UI](/redoc)** - Beautiful, responsive API documentation
- **[Swagger UI](/swagger)** - Interactive API testing interface
- **[OpenAPI Spec](openapi-spec.md)** - Full specification in YAML

## Quick Examples

### Check a Rate Limit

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

### Create a Rule

```bash
curl -X POST https://api.ratelimiter.com/v1/rules \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-api-key" \
  -d '{
    "id": "rule-api-default",
    "name": "Default API Limit",
    "key_pattern": "api:*",
    "algorithm": "token_bucket",
    "limit": 100,
    "burst": 10,
    "window": 60
  }'
```

### Health Check

```bash
curl https://api.ratelimiter.com/v1/health
```

## SDKs

Official SDKs are available for:

- **[Go](guide/usage-go.md)** - Go client library
- **[Python](guide/usage-python.md)** - Python client library
- **[Node.js](guide/usage-nodejs.md)** - Node.js client library
- **[Java](https://github.com/sdlc-team/rate-limiter-java)** - Java client library
- **[C#](https://github.com/sdlc-team/rate-limiter-dotnet)** - .NET client library

## Support

- **Documentation**: [docs.ratelimiter.com](https://docs.ratelimiter.com)
- **Issues**: [GitHub Issues](https://github.com/sdlc-team/rate-limiter/issues)
- **Support Email**: [support@sdlc-team.com](mailto:support@sdlc-team.com)
