# Error Codes Reference

Complete reference for all error codes returned by the Rate Limiter API.

## Error Response Format

All error responses follow this structure:

```json
{
  "error": {
    "code": "ERROR_CODE",
    "message": "Human-readable error message",
    "details": {
      "key": "value"
    },
    "request_id": "req-abc123"
  }
}
```

| Field | Type | Description |
|-------|------|-------------|
| `code` | string | Machine-readable error code |
| `message` | string | Human-readable description |
| `details` | object | Additional context (optional) |
| `request_id` | string | Unique request ID for debugging |

## HTTP Status Codes

| Status | Category | Description |
|--------|----------|-------------|
| 200 | Success | Request succeeded |
| 201 | Success | Resource created |
| 204 | Success | No content (successful delete) |
| 400 | Client Error | Invalid request |
| 401 | Client Error | Unauthorized |
| 403 | Client Error | Forbidden |
| 404 | Client Error | Not found |
| 409 | Client Error | Conflict |
| 422 | Client Error | Unprocessable entity |
| 429 | Client Error | Rate limit exceeded |
| 500 | Server Error | Internal error |
| 503 | Server Error | Service unavailable |

## Error Codes

### 4xx Client Errors

#### INVALID_REQUEST (400)

The request body is invalid or malformed.

**Example**

```json
{
  "error": {
    "code": "INVALID_REQUEST",
    "message": "Invalid request body",
    "details": {
      "field": "limit",
      "reason": "must be greater than 0"
    },
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Missing required fields
- Invalid data types
- Values out of range
- Malformed JSON

**Solution**
- Verify all required fields are present
- Check field types and formats
- Validate value ranges

#### UNAUTHORIZED (401)

Authentication failed or credentials missing.

**Example**

```json
{
  "error": {
    "code": "UNAUTHORIZED",
    "message": "Missing or invalid API key",
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Missing `X-API-Key` header
- Invalid API key
- Expired API key
- Revoked API key

**Solution**
- Include valid `X-API-Key` header
- Verify API key in dashboard
- Generate new key if needed

#### FORBIDDEN (403)

Request is not authorized even with valid credentials.

**Example**

```json
{
  "error": {
    "code": "FORBIDDEN",
    "message": "Admin privileges required",
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Attempting admin operations without admin key
- Accessing resources beyond plan limits
- IP whitelisting restrictions

**Solution**
- Use `X-Admin-Key` for admin operations
- Upgrade plan if needed
- Configure IP whitelist

#### NOT_FOUND (404)

Requested resource does not exist.

**Example**

```json
{
  "error": {
    "code": "NOT_FOUND",
    "message": "Rule not found",
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Invalid rule ID
- Resource was deleted
- Typo in resource identifier

**Solution**
- Verify resource ID
- List available resources
- Check deletion history

#### CONFLICT (409)

Resource already exists or conflicts with existing state.

**Example**

```json
{
  "error": {
    "code": "CONFLICT",
    "message": "Rule with this ID already exists",
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Duplicate rule ID
- Conflicting rule priority
- State mismatch

**Solution**
- Use unique IDs
- Adjust rule priorities
- Check existing resources

#### VALIDATION_ERROR (422)

Request validation failed.

**Example**

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Validation failed",
    "details": {
      "errors": [
        {
          "field": "limit",
          "message": "must be at least 1"
        },
        {
          "field": "window",
          "message": "must be at least 1 second"
        }
      ]
    },
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Business logic violations
- Invalid field combinations
- Constraint violations

**Solution**
- Review validation errors
- Adjust field values
- Check business rules

#### RATE_LIMIT_EXCEEDED (429)

Rate limit has been exceeded for the specified key.

**Example**

```json
{
  "error": {
    "code": "RATE_LIMIT_EXCEEDED",
    "message": "Rate limit exceeded for user:123",
    "details": {
      "limit": 100,
      "remaining": 0,
      "reset": 1712894400,
      "retry_after": 30
    },
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Too many requests from client
- Aggressive polling
- DDoS attack patterns

**Solution**
- Implement exponential backoff
- Check `retry_after` header
- Reduce request frequency

### 5xx Server Errors

#### INTERNAL_ERROR (500)

Unexpected internal server error.

**Example**

```json
{
  "error": {
    "code": "INTERNAL_ERROR",
    "message": "An unexpected error occurred",
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Unhandled exceptions
- Database connection issues
- Memory or resource exhaustion

**Solution**
- Wait and retry
- Contact support with `request_id`
- Check status page

#### SERVICE_UNAVAILABLE (503)

Service is temporarily unavailable.

**Example**

```json
{
  "error": {
    "code": "SERVICE_UNAVAILABLE",
    "message": "Service is under maintenance",
    "details": {
      "estimated_recovery": "2024-01-01T12:00:00Z"
    },
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Scheduled maintenance
- Redis connection failure
- High load throttling

**Solution**
- Wait for recovery
- Check status page
- Implement circuit breaker

#### GATEWAY_TIMEOUT (504)

Upstream service timeout.

**Example**

```json
{
  "error": {
    "code": "GATEWAY_TIMEOUT",
    "message": "Redis operation timed out",
    "request_id": "req-abc123"
  }
}
```

**Common Causes**
- Redis high latency
- Network issues
- Large Redis operations

**Solution**
- Retry with backoff
- Check Redis health
- Optimize queries

## Error Handling Best Practices

### 1. Always Check Status Code

```javascript
const response = await fetch('/v1/check', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ key: 'user:123', limit: 100, window: 60 })
});

if (!response.ok) {
  const error = await response.json();
  handle(error.error.code, error);
}
```

### 2. Implement Retry Logic

```javascript
async function checkRateLimit(key, retries = 3) {
  for (let i = 0; i < retries; i++) {
    try {
      return await check(key);
    } catch (error) {
      if (i === retries - 1) throw error;
      await sleep(Math.pow(2, i) * 1000); // Exponential backoff
    }
  }
}
```

### 3. Handle 429 Respectfully

```javascript
if (response.status === 429) {
  const retryAfter = parseInt(response.headers.get('Retry-After'));
  await sleep(retryAfter * 1000);
  // Retry request
}
```

### 4. Log Request IDs

```javascript
if (!response.ok) {
  const error = await response.json();
  logger.error('Rate limiter error', {
    code: error.error.code,
    requestId: error.error.request_id,
    message: error.error.message
  });
}
```

### 5. Use Circuit Breaker

```javascript
const circuitBreaker = new CircuitBreaker(checkRateLimit, {
  timeout: 3000,
  errorThresholdPercentage: 50,
  resetTimeout: 30000
});

circuitBreaker.on('open', () => {
  logger.warn('Circuit breaker opened, using fallback');
});

// Use fallback when circuit is open
const result = circuitBreaker.execute(key) || fallback(key);
```

## Support

If you encounter errors not covered here:

- Check the [status page](https://status.ratelimiter.com)
- Review [troubleshooting guide](../ops/troubleshooting.md)
- Contact [support@sdlc-team.com](mailto:support@sdlc-team.com)
- Include the `request_id` from the error response

## Error Migration

If you're upgrading from a previous version, see the [migration guide](../guide/migration.md) for changes to error codes.
