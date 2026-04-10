# API Endpoints Reference

Complete reference for all Rate Limiter API endpoints.

## Rate Limiting

### POST /check

Check if a request should be allowed based on rate limiting rules.

**Request**

```http
POST /v1/check
Content-Type: application/json
X-API-Key: your-api-key
```

**Request Body**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `key` | string | Yes | Unique identifier (user ID, API key, IP) |
| `algorithm` | string | No | Rate limiting algorithm (default: token_bucket) |
| `limit` | integer | Yes | Maximum requests per window |
| `burst` | integer | No | Burst capacity (token bucket only) |
| `window` | integer | Yes | Time window in seconds |
| `metadata` | object | No | Optional metadata |

**Response (200 OK)**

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

**Response (429 Too Many Requests)**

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

## Configuration

### GET /rules

List all configured rate limit rules.

**Request**

```http
GET /v1/rules
X-API-Key: your-api-key
```

**Query Parameters**

| Parameter | Type | Description |
|-----------|------|-------------|
| `page` | integer | Page number (default: 1) |
| `limit` | integer | Items per page (default: 20) |
| `enabled` | boolean | Filter by enabled status |

**Response**

```json
{
  "rules": [
    {
      "id": "rule-api-default",
      "name": "Default API Limit",
      "description": "Default rate limit for API clients",
      "key_pattern": "api:*",
      "algorithm": "token_bucket",
      "limit": 100,
      "burst": 10,
      "window": 60,
      "priority": 50,
      "enabled": true,
      "created_at": "2024-01-01T00:00:00Z",
      "updated_at": "2024-01-01T00:00:00Z"
    }
  ],
  "total": 1
}
```

### POST /rules

Create a new rate limit rule.

**Request**

```http
POST /v1/rules
Content-Type: application/json
X-API-Key: your-api-key
```

**Request Body**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | Yes | Unique rule identifier |
| `name` | string | Yes | Human-readable name |
| `description` | string | No | Rule description |
| `key_pattern` | string | Yes | Pattern to match keys |
| `algorithm` | string | No | Algorithm (default: token_bucket) |
| `limit` | integer | Yes | Maximum requests |
| `burst` | integer | No | Burst capacity |
| `window` | integer | Yes | Window in seconds |
| `priority` | integer | No | Priority (0-100, default: 50) |
| `enabled` | boolean | No | Active status (default: true) |

**Response (201 Created)**

Returns the created rule object.

### GET /rules/{ruleId}

Get a specific rate limit rule.

**Request**

```http
GET /v1/rules/rule-api-default
X-API-Key: your-api-key
```

**Response**

Returns the rule object.

### PUT /rules/{ruleId}

Update an existing rate limit rule.

**Request**

```http
PUT /v1/rules/rule-api-default
Content-Type: application/json
X-API-Key: your-api-key
```

**Request Body**

Same as POST /rules (all fields optional except id).

**Response**

Returns the updated rule object.

### DELETE /rules/{ruleId}

Delete a rate limit rule.

**Request**

```http
DELETE /v1/rules/rule-api-default
X-API-Key: your-api-key
```

**Response (204 No Content)**

Rule deleted successfully.

## Admin

### POST /reset

Manually reset the rate limit counter for a specific key. Requires admin privileges.

**Request**

```http
POST /v1/reset
Content-Type: application/json
X-API-Key: your-api-key
X-Admin-Key: your-admin-key
```

**Request Body**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `key` | string | Yes | Key to reset |

**Response (200 OK)**

```json
{
  "success": true,
  "key": "user:123"
}
```

## Monitoring

### GET /health

Check service health and connectivity.

**Request**

```http
GET /v1/health
```

**Response (200 OK)**

```json
{
  "status": "healthy",
  "redis": "connected",
  "uptime": 3600
}
```

**Response (503 Service Unavailable)**

```json
{
  "status": "unhealthy",
  "error": "redis connection failed"
}
```

### GET /metrics

Expose metrics in Prometheus format.

**Request**

```http
GET /v1/metrics
X-API-Key: your-api-key
```

**Response (200 OK)**

```text
# HELP rate_limit_requests_total Total number of rate limit checks
# TYPE rate_limit_requests_total counter
rate_limit_requests_total{algorithm="token_bucket"} 12345
rate_limit_requests_total{algorithm="sliding_window"} 6789

# HELP rate_limit_allowed_total Total number of allowed requests
# TYPE rate_limit_allowed_total counter
rate_limit_allowed_total 11500

# HELP rate_limit_denied_total Total number of denied requests
# TYPE rate_limit_denied_total counter
rate_limit_denied_total 845

# HELP rate_limit_latency_seconds Latency of rate limit checks
# TYPE rate_limit_latency_seconds histogram
rate_limit_latency_seconds_bucket{le="0.001"} 11000
rate_limit_latency_seconds_bucket{le="0.005"} 11900
rate_limit_latency_seconds_bucket{le="+Inf"} 12000

# HELP rate_limit_redis_connections Current Redis connections
# TYPE rate_limit_redis_connections gauge
rate_limit_redis_connections 85

# HELP rate_limit_redis_errors Total Redis errors
# TYPE rate_limit_redis_errors counter
rate_limit_redis_errors 12
```

## Endpoint Summary

| Endpoint | Method | Auth | Description |
|----------|--------|------|-------------|
| `/check` | POST | API Key | Check rate limit |
| `/reset` | POST | API Key + Admin | Reset rate limit |
| `/rules` | GET | API Key | List rules |
| `/rules` | POST | API Key | Create rule |
| `/rules/{ruleId}` | GET | API Key | Get rule |
| `/rules/{ruleId}` | PUT | API Key | Update rule |
| `/rules/{ruleId}` | DELETE | API Key | Delete rule |
| `/health` | GET | None | Health check |
| `/metrics` | GET | API Key | Prometheus metrics |

## Rate Limits

The API itself is rate limited per plan:

| Plan | Requests/Hour | Burst |
|------|---------------|-------|
| Free | 10,000 | 100 |
| Basic | 100,000 | 500 |
| Pro | 1,000,000 | 2,000 |
| Enterprise | Unlimited | - |

Use the `X-Plan` header to specify your plan tier when using custom deployments.
