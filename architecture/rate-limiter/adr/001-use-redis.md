# ADR-001: Use Redis for Distributed State Storage

**Status:** Accepted  
**Date:** 2026-04-10  
**Context:** Rate Limiter Architecture Design

## Context

We need a distributed state storage solution for the rate limiter to maintain consistent rate limits across multiple service instances. The system must support high throughput (10K+ req/sec), low latency (< 5ms), and provide atomic operations for accurate rate limiting.

## Decision

**Use Redis Cluster as the primary state storage layer.**

## Alternatives Considered

### 1. In-Memory Maps (Go sync.Map, Concurrent Map)
**Pros:**
- Lowest latency (nanoseconds)
- No network overhead
- Simple implementation

**Cons:**
- Not distributed - each instance has independent state
- Rate limits inconsistent across instances
- Request routing affects limits (if client hits different instances)
- Data loss on restarts
- No shared state for horizontal scaling

**Verdict:** Rejected - violates distributed rate limiting requirement

### 2. Database (PostgreSQL with Row-Level Locking)
**Pros:**
- Strong consistency (ACID)
- Persistent storage
- Complex query capabilities
- Existing infrastructure

**Cons:**
- High latency (10-50ms per check)
- Write contention on hot rows
- Limited throughput for high-volume APIs
- Overkill for simple counter operations

**Verdict:** Rejected - performance bottleneck for rate limiting use case

### 3. Memcached
**Pros:**
- Fast in-memory operations
- Simple key-value interface
- Horizontal scaling

**Cons:**
- No atomic operations (except CAS)
- No Lua scripting support
- Limited data structures
- No persistence
- CAS-based rate limiting requires multiple round trips

**Verdict:** Rejected - lacks atomic multi-step operations

### 4. Etcd
**Pros:**
- Strong consistency
- Distributed coordination
- Watch capabilities
- Key-value API

**Cons:**
- Higher latency than Redis (5-15ms)
- Not optimized for high-throughput counters
- Designed for configuration, not rate limiting
- Smaller operational footprint

**Verdict:** Rejected - not optimized for high-throughput rate limiting

### 5. Redis Cluster (Selected)
**Pros:**
- Sub-millisecond latency
- Atomic operations via Lua scripts
- Native data structures (Sorted Sets, Hashes)
- Built-in expiration (TTL)
- Horizontal scaling via cluster mode
- Persistence options (RDB/AOF)
- Mature ecosystem and tooling
- Lua scripting for complex operations
- Pub/Sub for invalidation

**Cons:**
- Additional infrastructure component
- Requires operational expertise
- Memory-intensive (all data in RAM)

**Verdict:** Accepted - best fit for distributed rate limiting

## Consequences

### Positive
- Consistent rate limits across all instances
- High throughput with sub-millisecond latency
- Atomic operations ensure accurate counting
- Built-in expiration handles key cleanup
- Horizontal scaling supports growth
- Redis ecosystem provides monitoring tools

### Negative
- Additional infrastructure complexity
- Requires Redis operational expertise
- Memory costs proportional to active clients
- Redis becomes single point of concern (mitigated by clustering)

### Mitigations
- Redis Cluster with replicas for high availability
- Sentinel for automatic failover
- Circuit breaker for Redis connectivity
- Fallback to in-memory cache during outages (optional)
- Memory monitoring and alerting

## Implementation Details

**Redis Cluster Configuration:**
- 3 master nodes with 3 replicas (6-node minimum)
- Hash slot-based sharding on client ID
- AOF persistence with fsync every second
- maxmemory-policy: allkeys-lru
- Connection pooling with 50 connections per instance

**Key Design:**
```
ratelimit:{client_id}:{policy_id}
```

**Operations:**
- All rate limit checks executed as atomic Lua scripts
- TTL automatically set based on policy window
- No background cleanup required

## Related Decisions

- ADR-002: Token Bucket Algorithm (relies on Redis Lua scripting)
- ADR-003: Middleware Pattern (depends on distributed state)
- ADR-004: Prometheus Metrics (complements Redis observability)

## References

- Redis Cluster Documentation: https://redis.io/docs/management/scaling/
- Redis Lua Scripting: https://redis.io/docs/manual/programmability/
