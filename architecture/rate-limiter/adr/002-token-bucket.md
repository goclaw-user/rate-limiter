# ADR-002: Use Token Bucket Algorithm for Rate Limiting

**Status:** Accepted  
**Date:** 2026-04-10  
**Context:** Rate Limiter Architecture Design

## Context

We need to select a rate limiting algorithm that provides accurate throttling, handles traffic bursts gracefully, and performs well at high throughput. The algorithm must work with Redis storage and support various rate limit patterns.

## Decision

**Use Token Bucket as the default rate limiting algorithm, with Sliding Window available for strict limits.**

## Alternatives Considered

### 1. Fixed Window Counter
**Concept:** Counter resets at fixed intervals (e.g., every minute). Deny if counter > threshold.

**Pros:**
- Lowest memory footprint (O(1))
- Fastest performance (O(1))
- Simple implementation
- Easy to understand

**Cons:**
- Burst at window boundaries (double requests at `:59` and `:00`)
- Less precise control
- "Thundering herd" potential
- Users can exploit boundary timing

**Example:** Limit 100 req/min
- 100 requests at 14:59:59
- 100 requests at 15:00:01
- Result: 200 requests in 2 seconds, violating intended rate

**Verdict:** Rejected as default - boundary spikes unacceptable for most APIs

### 2. Leaky Bucket
**Concept:** Requests go through a "bucket" that leaks at a fixed rate. Bucket has maximum capacity.

**Pros:**
- Smooths traffic patterns
- Consistent request spacing
- Good for bandwidth throttling

**Cons:**
- Doesn't allow bursts (or very limited)
- More complex to implement in Redis
- Request queuing complicates API flow
- Less intuitive for API rate limiting

**Verdict:** Rejected - burst handling is important for API use cases

### 3. Sliding Window Log
**Concept:** Track all request timestamps in a rolling window. Deny if count > threshold.

**Pros:**
- Highly accurate rate limiting
- No burst capacity issues
- Precise per-second control
- Fair distribution

**Cons:**
- Higher memory usage (O(n) per window)
- Slower with high request rates (O(log n) for ZADD)
- Redis memory overhead with many keys
- Complex cleanup (ZREMRANGEBYSCORE on every check)

**Performance Impact:**
- At 10K requests/sec with 60s window: ~600K sorted set entries
- Memory per client: ~16 bytes per entry (timestamp) + overhead
- Latency increases with window size

**Verdict:** Keep as optional for strict limits, not default

### 4. Token Bucket (Selected)
**Concept:** Tokens added to bucket at fixed rate. Each request consumes tokens. Bucket refills over time.

**Pros:**
- Burst capacity allows traffic spikes (improves UX)
- Smooth throttling behavior
- Predictable memory footprint (O(1) per key)
- O(1) time complexity (single Redis operation)
- Intuitive for API rate limiting
- Flexible burst/average rate control
- Works well with Redis atomic operations

**Cons:**
- Less precise for very low-rate limits (e.g., 1 req/hour)
- Requires clock synchronization (mitigated by using Redis time)
- Tokens can be "wasted" if not used

**Example:** Limit 100 req/min with burst capacity of 20
- Bucket refills at 1.67 tokens/sec (100/60)
- Bucket holds max 100 tokens
- Client can burst 100 requests instantly
- Then limited to 1.67 req/sec until bucket refills

**Verdict:** Accepted - best balance of accuracy, performance, and UX

## Comparison Summary

| Aspect | Token Bucket | Sliding Window | Fixed Window |
|--------|--------------|----------------|--------------|
| Accuracy | High | Very High | Medium |
| Memory | O(1) per key | O(n) per window | O(1) per key |
| Latency | O(1) | O(log n) | O(1) |
| Burst Handling | Built-in | None | Boundary spikes |
| Use Case | APIs, general | Strict limits | High volume |
| Complexity | Medium | High | Low |
| UX | Good (bursts) | Fair | Poor (spikes) |

## Why Token Bucket Wins for APIs

1. **Burst Tolerance:** Real users don't make perfectly spaced requests. Bursts should be allowed within reason.

2. **Better UX:** Waiting for bucket refill is more intuitive than "wait until next minute starts."

3. **Predictable Behavior:** Users understand "you have X tokens, they refill at Y rate."

4. **Performance:** O(1) with constant memory is critical for high-throughput APIs.

5. **Flexibility:** Separate burst capacity and refill rate provide fine-grained control.

## Implementation

**Redis Lua Script:**
```lua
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

**Key Storage:**
```
ratelimit:{client_id}:{policy_id}
  tokens: integer
  last_refill: unix_ms
```

**TTL Strategy:**
- TTL = refill time for full bucket = `capacity / refill_rate`
- Example: 100 tokens, 1.67/sec refill → 60s TTL

## When to Use Sliding Window Instead

Sliding window should be available for:

1. **Strict Rate Enforcement:** Zero burst tolerance required
2. **Low-Frequency Operations:** < 10 req/min, high-stakes operations
3. **Resource-Intensive Tasks:** Where precise control outweighs performance

**Example Configuration:**
```json
{
  "policy_id": "expensive_operation",
  "algorithm": "sliding_window",
  "limit": 5,
  "window": 60
}
```

## Consequences

### Positive
- Improved UX with burst capacity
- Consistent performance at high throughput
- Predictable memory usage
- Intuitive policy configuration
- Works seamlessly with Redis atomic operations

### Negative
- Less precise for very low rates (use sliding window)
- Requires careful burst capacity tuning
- Tokens "wasted" if not used

### Mitigations
- Offer sliding window as alternative for strict limits
- Provide policy defaults based on use case
- Monitor and alert on burst anomalies
- Document trade-offs clearly

## Related Decisions

- ADR-001: Use Redis (enables atomic Lua scripting)
- ADR-003: Middleware Pattern (algorithm executed in middleware)
- ADR-004: Prometheus Metrics (monitor token distribution)

## References

- Token Bucket Wikipedia: https://en.wikipedia.org/wiki/Token_bucket
- Rate Limiting Algorithms Comparison: https://konghq.com/blog/how-to-design-a-scalable-rate-limiting-algorithm
