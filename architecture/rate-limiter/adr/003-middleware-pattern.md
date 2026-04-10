# ADR-003: Use Middleware Pattern for Rate Limiting Integration

**Status:** Accepted  
**Date:** 2026-04-10  
**Context:** Rate Limiter Architecture Design

## Context

We need to decide how the rate limiter integrates with existing services. Options include standalone service, middleware layer, embedded library, or API gateway integration.

## Decision

**Implement as both a standalone middleware service and embeddable library, with middleware pattern as primary integration approach.**

## Alternatives Considered

### 1. Standalone Proxy Service
**Concept:** All API traffic routes through rate limiter proxy before reaching application.

**Pros:**
- Centralized control
- Language-agnostic
- Zero application code changes
- Single point of configuration

**Cons:**
- Additional network hop (latency increase)
- Single point of failure
- Requires request/response buffering
- Adds infrastructure complexity
- Harder to do context-aware limiting (user ID vs IP)
- TLS termination complexity

**Verdict:** Rejected as primary - adds unnecessary latency and complexity

### 2. API Gateway Integration
**Concept:** Rate limiting built into API gateway (Kong, Envoy, NGINX).

**Pros:**
- Existing infrastructure leverage
- No additional service to manage
- Well-maintained solutions
- Enterprise features (auth, logging)

**Cons:**
- Limited flexibility in algorithms
- Complex custom rules require scripting
- Vendor lock-in
- Harder to integrate with custom metrics
- Limited admin capabilities
- Not all gateways support all features

**Verdict:** Good for simple use cases, but insufficient for our requirements

### 3. Embedded Library Only
**Concept:** Rate limiter compiled into each application.

**Pros:**
- Lowest latency (no network hop)
- Direct access to request context
- Language-specific optimizations
- No additional infrastructure

**Cons:**
- Version synchronization across services
- Inconsistent policies if not careful
- Duplicate Redis connection pools
- Harder to update/roll out changes
- Each service must implement same logic

**Verdict:** Good for performance, but operational overhead

### 4. Middleware Pattern (Selected)
**Concept:** Rate limiter as middleware layer that can be:
- Deployed as standalone service (sidecar or middleware server)
- Embedded as library in applications
- Integrated into API gateway as plugin

**Pros:**
- Flexible deployment options
- Consistent implementation across services
- Central configuration management
- Can be upgraded independently
- Supports multiple algorithms via configuration
- Context-aware limiting (user ID, API key, etc.)
- Works with existing request/response pipeline
- Language-agnostic at protocol level

**Cons:**
- Requires application framework support for middleware
- More complex than simple library
- Network latency if deployed as service

**Verdict:** Accepted - best balance of flexibility, performance, and operational simplicity

## Middleware Architecture

### Request Flow

```
┌──────────────┐
│   Client     │
└──────┬───────┘
       │ HTTP Request
       ▼
┌─────────────────────────────────────────────┐
│         Application / API Gateway            │
│                                             │
│  ┌─────────────────────────────────────┐   │
│  │      Rate Limiter Middleware        │   │
│  │                                     │   │
│  │  1. Extract client ID              │   │
│  │  2. Resolve policy                 │   │
│  │  3. Call rate check service        │   │
│  │  4. Inject response headers        │   │
│  │  5. Allow/Deny request             │   │
│  └─────────────────────────────────────┘   │
│                                             │
│  If allowed: → Application Logic            │
│  If denied: → 429 Too Many Requests        │
└─────────────────────────────────────────────┘
```

### Deployment Options

#### Option A: Standalone Middleware Service
```
Client → Load Balancer → Rate Limiter Service → Application
```

**Use Case:** When you want centralized control and can tolerate extra hop.

**Pros:**
- Single rate limiter instance to manage
- Easy to update and monitor
- Language-agnostic for applications

**Cons:**
- Additional network latency (~2-5ms)
- Single point of concern (mitigated by clustering)

#### Option B: Sidecar Pattern
```
┌────────────┐     ┌──────────────────┐
│  App Pod   │────▶│ Rate Limiter     │
│            │     │ Sidecar          │
└────────────┘     └──────────────────┘
```

**Use Case:** Kubernetes environments, microservices.

**Pros:**
- Shared localhost connection (minimal latency)
- Co-deployed with app
- Independent scaling

**Cons:**
- One sidecar per pod (resource overhead)
- Complexity in orchestration

#### Option C: Embedded Library
```
Application (with rate limiter library) → Redis
```

**Use Case:** High-performance requirements, low-latency SLAs.

**Pros:**
- Lowest latency (no network hop)
- Direct access to request context
- Language-optimized

**Cons:**
- Must update each app for changes
- Inconsistent versions risk

#### Option D: API Gateway Plugin
```
Client → API Gateway → Application
         (with rate limiter plugin)
```

**Use Case:** Already using API gateway, simple rate limits.

**Pros:**
- Leverages existing infrastructure
- Zero code changes
- Good for IP-based limits

**Cons:**
- Limited context access
- Gateway-specific implementation

### Middleware Interface

**Go Example:**
```go
type RateLimiterMiddleware struct {
    client      RedisClient
    policyStore PolicyStore
    metrics     MetricsCollector
}

func (m *RateLimiterMiddleware) Handler(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Extract client identifier
        clientID := extractClientID(r)
        
        // Resolve policy
        policy, err := m.policyStore.GetPolicy(r)
        if err != nil {
            // Fail open or closed based on config
            next.ServeHTTP(w, r)
            return
        }
        
        // Check rate limit
        result, err := m.checkRateLimit(clientID, policy)
        if err != nil {
            // Handle Redis errors
            m.metrics.RecordError(err)
            // Fail open or closed
        }
        
        // Inject headers
        w.Header().Set("X-RateLimit-Limit", result.Limit)
        w.Header().Set("X-RateLimit-Remaining", result.Remaining)
        w.Header().Set("X-RateLimit-Reset", result.ResetAt)
        
        // Allow or deny
        if result.Allowed {
            next.ServeHTTP(w, r)
        } else {
            w.Header().Set("Retry-After", result.RetryAfter)
            w.WriteHeader(http.StatusTooManyRequests)
            w.Write([]byte("Rate limit exceeded"))
        }
    })
}
```

**JavaScript/Node Example:**
```javascript
function rateLimiterMiddleware(redisClient, policyStore) {
    return async (req, res, next) => {
        const clientID = extractClientID(req);
        const policy = await policyStore.getPolicy(req);
        
        const result = await checkRateLimit(clientID, policy);
        
        res.setHeader('X-RateLimit-Limit', result.limit);
        res.setHeader('X-RateLimit-Remaining', result.remaining);
        res.setHeader('X-RateLimit-Reset', result.resetAt);
        
        if (result.allowed) {
            next();
        } else {
            res.setHeader('Retry-After', result.retryAfter);
            res.status(429).json({ error: 'Rate limit exceeded' });
        }
    };
}
```

## Why Middleware Pattern Wins

1. **Flexibility:** Multiple deployment options for different use cases
2. **Consistency:** Single codebase, regardless of deployment
3. **Context Awareness:** Full access to request data (headers, body, JWT)
4. **Separation of Concerns:** Rate limiting is independent of business logic
5. **Upgradability:** Update middleware without touching applications
6. **Observability:** Centralized logging and metrics
7. **Testing:** Easier to test in isolation

## Implementation Strategy

### Phase 1: Core Library
- Implement rate limiting logic
- Redis integration
- Policy management
- Metrics collection

### Phase 2: Middleware Wrappers
- Go HTTP middleware
- Express.js middleware
- Python Django/FastAPI middleware
- Java Spring Boot filter

### Phase 3: Standalone Service
- gRPC/HTTP API for rate checks
- Admin API for configuration
- Service discovery integration

### Phase 4: Integrations
- Kubernetes sidecar
- API gateway plugins (Kong, Envoy)
- Service mesh integration

## Response Headers Specification

All rate-limited responses MUST include:

```
X-RateLimit-Limit: <max_requests>
X-RateLimit-Remaining: <requests_left>
X-RateLimit-Reset: <unix_timestamp>
X-RateLimit-Reset-After: <seconds_until_reset> (optional)
Retry-After: <seconds_to_wait> (on 429 only)
```

## Consequences

### Positive
- Flexible deployment for different needs
- Consistent behavior across services
- Centralized configuration management
- Easy to upgrade and maintain
- Works with multiple frameworks

### Negative
- More complex than simple library
- Requires middleware support in frameworks
- Network latency if deployed as service

### Mitigations
- Provide embedded library option for latency-critical apps
- Offer pre-built middleware for popular frameworks
- Document best practices for each deployment option
- Provide performance benchmarks for each option

## Related Decisions

- ADR-001: Use Redis (middleware calls Redis for rate checks)
- ADR-002: Token Bucket (algorithm executed in middleware)
- ADR-004: Prometheus Metrics (middleware emits metrics)

## References

- Express Middleware Pattern: https://expressjs.com/en/guide/writing-middleware.html
- Go HTTP Middleware: https://github.com/justinas/alice
