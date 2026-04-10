# Distributed Rate Limiter Architecture

**Version:** 1.0  
**Status:** Proposed  
**Author:** Architect  
**Date:** 2026-04-10

---

## Overview

A distributed rate limiter service that provides consistent API rate limiting across multiple service instances using Redis for distributed state. The system supports multiple algorithms, real-time configuration, and comprehensive metrics.

## Architecture Components

### 1. Rate Limiter Middleware/Service

```
┌─────────────────────────────────────────────────────────────┐
│                     API Gateway / App Layer                  │
└────────────────────┬────────────────────────────────────────┘
                     │
┌────────────────────▼────────────────────────────────────────┐
│                 Rate Limiter Middleware                      │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐        │
│  │   Request    │  │   Identity  │  │   Algorithm │        │
│  │  Extractor   │  │   Resolver   │  │   Selector  │        │
│  └──────────────┘  └──────────────┘  └──────────────┘        │
│         │                 │                 │                │
│         └─────────────────┼─────────────────┘                │
│                           ▼                                  │
│                  ┌────────────────┐                          │
│                  │ Rate Check     │                          │
│                  │ Engine         │                          │
│                  └────────┬───────┘                          │
└───────────────────────────┼──────────────────────────────────┘
                            │
                            ▼
┌───────────────────────────────────────────────────────────────┐
│                      Redis Cluster                             │
│  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐           │
│  │ Shard 1 │  │ Shard 2 │  │ Shard 3 │  │ Shard 4 │           │
│  └─────────┘  └─────────┘  └─────────┘  └─────────┘           │
└───────────────────────────────────────────────────────────────┘
```

**Middleware Flow:**

1. **Request Extraction:** Extract client identifier (IP, API key, user ID)
2. **Identity Resolution:** Map to rate limit policy (free tier, premium, etc.)
3. **Algorithm Selection:** Choose appropriate algorithm per policy
4. **Rate Check:** Atomic Redis operation for rate evaluation
5. **Response Headers:** Inject rate limit metadata (X-RateLimit-*, Retry-After)

### 2. Storage Layer (Redis Cluster)

**Redis Cluster Configuration:**

- **Topology:** 6-node cluster (3 master + 3 replica)
- **Sharding Strategy:** Hash slot-based on client ID
- **Persistence:** AOF with fsync every second
- **Memory Management:** Allkeys-lru with maxmemory-policy
- **Connection Pooling:** 50 connections per instance
- **Timeout:** 2000ms read/write, 5000ms command execution

**Key Design:**

```
ratelimit:{client_id}:{window}:{identifier}
```

Example: `ratelimit:user:12345:60:api_write` (user 12345, 60s window, api_write policy)

### 3. Metrics Collection (Prometheus)

**Metrics Exposed:**

| Metric Name | Type | Labels | Description |
|-------------|------|--------|-------------|
| `rate_limit_requests_total` | Counter | client_id, policy, decision | Total rate limit checks |
| `rate_limit_decisions` | Counter | client_id, policy, decision | Allow/Deny decisions |
| `rate_limit_tokens_remaining` | Gauge | client_id, policy | Current tokens/bucket |
| `rate_limit_latency_seconds` | Histogram | operation | Redis operation latency |
| `rate_limit_errors_total` | Counter | error_type, operation | Error occurrences |

**Prometheus Endpoint:** `GET /metrics`

### 4. Admin API for Configuration

**Capabilities:**

- Create/update/delete rate limit policies
- Real-time policy updates (no restart required)
- View current rate limit status per client
- Bulk policy operations
- Policy versioning and rollback

---

## Algorithm Selection

### Token Bucket Algorithm (Recommended Default)

**Concept:** Tokens are added to a bucket at a fixed rate. Each request consumes tokens. If bucket is empty, request is denied.

**Redis Implementation:**

```lua
-- Token bucket check with Lua script for atomicity
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local tokens = tonumber(ARGV[2])
local interval = tonumber(ARGV[3])
local now = tonumber(ARGV[4])

local info = redis.call('HMGET', key, 'tokens', 'last_refill')
local current_tokens = tonumber(info[1]) or capacity
local last_refill = tonumber(info[2]) or now

-- Refill tokens based on elapsed time
local elapsed = now - last_refill
local new_tokens = math.min(capacity, current_tokens + math.floor(elapsed * tokens / interval))

-- Check if request can proceed
local allowed = new_tokens >= 1
local updated_tokens = allowed and (new_tokens - 1) or new_tokens

-- Update state
redis.call('HMSET', key, 'tokens', updated_tokens, 'last_refill', now)
redis.call('EXPIRE', key, interval)

return {allowed, updated_tokens}
```

**Advantages:**
- Burst capacity allows traffic spikes
- Smooth throttling behavior
- Predictable memory footprint
- O(1) time complexity

**Disadvantages:**
- Less precise for low-rate limits
- Requires clock synchronization (mitigated by using Redis time)

**Use Cases:**
- API rate limiting (e.g., 1000 requests/hour with bursts)
- Feature throttling (e.g., 5 expensive operations/minute)
- User-tier based limits

### Sliding Window Log Algorithm

**Concept:** Track timestamps of all requests in a rolling window. Deny if count exceeds threshold.

**Redis Implementation:**

```lua
-- Sliding window log check
local key = KEYS[1]
local window = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

-- Remove old entries outside window
redis.call('ZREMRANGEBYSCORE', key, '-inf', now - window)

-- Get current count
local count = redis.call('ZCARD', key)

-- Check limit
local allowed = count < limit
if allowed then
    redis.call('ZADD', key, now, now)
    redis.call('EXPIRE', key, window)
end

return {allowed, count + (allowed and 1 or 0)}
```

**Advantages:**
- Highly accurate rate limiting
- No burst capacity issues
- Precise per-second control

**Disadvantages:**
- Higher memory usage (O(n) per window)
- Slower with high request rates (O(log n))
- Redis memory overhead with many keys

**Use Cases:**
- Strict rate enforcement (no bursts)
- Low-frequency, high-stakes operations
- Resource-intensive operations

### Fixed Window Counter Algorithm

**Concept:** Counter resets at fixed intervals (e.g., every minute). Deny if counter exceeds threshold.

**Redis Implementation:**

```lua
-- Fixed window counter
local key = KEYS[1]
local window = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local window_start = math.floor(now / window) * window

local window_key = key .. ':' .. window_start

local count = tonumber(redis.call('GET', window_key)) or 0
local allowed = count < limit

if allowed then
    redis.call('INCR', window_key)
    redis.call('EXPIRE', window_key, window)
end

return {allowed, allowed and (count + 1) or count}
```

**Advantages:**
- Lowest memory footprint (O(1))
- Fastest performance (O(1))
- Simple implementation

**Disadvantages:**
- Burst at window boundaries (double requests at boundary)
- Less precise control
- "Thundering herd" potential

**Use Cases:**
- High-volume, low-criticality APIs
- Simple rate limiting needs
- When memory is constrained

### Algorithm Comparison

| Metric | Token Bucket | Sliding Window | Fixed Window |
|--------|--------------|----------------|--------------|
| Accuracy | High | Very High | Medium |
| Memory | O(1) per key | O(n) per window | O(1) per key |
| Latency | O(1) | O(log n) | O(1) |
| Burst Handling | Built-in | None | Boundary spikes |
| Use Case | APIs, general | Strict limits | High volume |
| Complexity | Medium | High | Low |

**Recommendation:** Token bucket as default with sliding window available for strict limits.

---

## Data Structure Design

### Redis Key Patterns

#### Rate Limit State Keys

```
ratelimit:{client_id}:{policy_id}
```

**Example:** `ratelimit:user:12345:api_standard`

**Hash Fields:**
- `tokens`: Current token count
- `last_refill`: Last refill timestamp (Unix ms)
- `policy_version`: Policy version for consistency

#### Configuration Keys

```
ratelimit:policy:{policy_id}
```

**Hash Fields:**
- `algorithm`: `token_bucket` | `sliding_window` | `fixed_window`
- `capacity`: Max tokens/requests
- `rate`: Tokens per second (for token bucket)
- `window`: Window size in seconds
- `burst_capacity`: Additional burst tokens (optional)
- `priority`: Policy priority (0-100)
- `created_at`: Creation timestamp
- `updated_at`: Last update timestamp

#### Client-Policy Mapping

```
ratelimit:client:{client_id}:policies
```

**Sorted Set:** Score = priority, Member = policy_id

#### Metrics/Counters

```
ratelimit:metrics:{client_id}:{policy_id}:{date}
```

**Hash Fields:**
- `requests_total`: Total requests
- `allowed_total`: Allowed requests
- `denied_total`: Denied requests
- `last_reset`: Last reset time

### Expiration Strategy

**Policy-based TTL:**
- Token bucket: `rate * capacity` (full refill time)
- Sliding window: Window size
- Fixed window: Window size

**Lazy Cleanup:**
- Keys expire automatically via Redis TTL
- No background cleanup process needed
- Configurable TTL multipliers for edge cases

**Memory Optimization:**
- Keys for inactive clients expire naturally
- Policies persist (no TTL)
- Metrics keys: 7-day retention, then archive

---

## Scaling Strategy

### Horizontal Scaling

**Stateless Design:**
- Rate limiter instances are stateless
- All state stored in Redis cluster
- Multiple instances behind load balancer

**Redis Cluster Scaling:**
- Start with 3 master + 3 replica nodes
- Add masters as traffic grows (up to 1000 nodes)
- Automatic rebalancing with hash slots
- Read replicas for metrics queries

### Failure Scenarios

**Redis Node Failure:**
- Replica promotes to master automatically
- Client reconnects with retry logic
- Graceful degradation to in-memory cache (optional)

**Redis Cluster Partition:**
- Majority partition continues accepting writes
- Minority partition fails fast (returns 503)
- Client-side retry with exponential backoff

**Rate Limiter Service Failure:**
- Fail-open mode (allow all traffic) or fail-closed (deny all)
- Configurable per environment
- Circuit breaker pattern for Redis connectivity

**Cascading Failures:**
- Rate limit checks timeout after 200ms
- Fallback to cached last-known state
- Alert on high error rates

### Performance Targets

| Metric | Target | P95 | P99 |
|--------|--------|-----|-----|
| Rate check latency | < 5ms | < 10ms | < 20ms |
| Redis operation latency | < 2ms | < 5ms | < 10ms |
| Throughput | 10K req/sec | 50K req/sec | 100K req/sec |
| Memory usage | < 100MB | < 500MB | < 1GB |

---

## Deployment Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                         Load Balancer                             │
└───────────────┬─────────────────────────────────────┬────────────┘
                │                                     │
┌───────────────▼─────────────┐     ┌─────────────────▼────────────┐
│   Rate Limiter Instance 1   │     │   Rate Limiter Instance N   │
│   - Stateless               │     │   - Stateless               │
│   - Horizontal scaling      │     │   - Horizontal scaling      │
└───────────────┬─────────────┘     └─────────────────┬────────────┘
                │                                     │
                └──────────────┬──────────────────────┘
                               │
┌──────────────────────────────▼───────────────────────────────────┐
│                      Redis Cluster (Sentinel)                    │
│  ┌─────────┐  ┌─────────┐  ┌─────────┐  ┌─────────┐             │
│  │ Master  │  │ Master  │  │ Master  │  │ Replica │             │
│  │ Shard 1 │  │ Shard 2 │  │ Shard 3 │  │   ...   │             │
│  └─────────┘  └─────────┘  └─────────┘  └─────────┘             │
└──────────────────────────────────────────────────────────────────┘
                               │
┌──────────────────────────────▼───────────────────────────────────┐
│                     Prometheus + Grafana                          │
│  - Scrap metrics every 15s                                        │
│  - Alert on high error rates                                     │
│  - Dashboard visualization                                       │
└───────────────────────────────────────────────────────────────────┘
```

---

## Security Considerations

1. **API Key Management:** Secure storage of admin API keys
2. **Rate Limit Evasion:** Protect against IP spoofing, token farming
3. **Redis Security:** TLS encryption, ACL-based access control
4. **Injection Prevention:** Validate all client identifiers before use
5. **DDoS Protection:** Rate limit the rate limiter itself (self-protection)

---

## Monitoring & Observability

**Key Alerts:**

- Rate limiter error rate > 1% for 5 minutes
- Redis connection failures > 5% for 2 minutes
- P99 latency > 50ms for 10 minutes
- Memory usage > 80% of capacity
- Policy update failures

**Dashboards:**

- Request throughput by policy
- Allow/deny ratios over time
- Token distribution across clients
- Redis cluster health metrics
- Top consumers by request count

---

## Next Steps

1. Review and approve architecture
2. Implement core rate limiting engine
3. Build Redis cluster infrastructure
4. Develop admin API endpoints
5. Integrate Prometheus metrics
6. Load testing and performance tuning
7. Security audit
8. Production rollout

---

## References

- ADRs: See `adr/` directory for detailed decision records
- API Specification: See `openapi.yaml` for full API contracts
- Redis Documentation: https://redis.io/docs/
- Rate Limiting Algorithms: https://konghq.com/blog/how-to-design-a-scalable-rate-limiting-algorithm
