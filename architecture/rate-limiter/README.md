# Distributed Rate Limiter Architecture

This directory contains the complete architecture design for a distributed rate limiter service.

## 📁 Contents

- **ARCHITECTURE.md** - Complete system architecture overview
- **openapi.yaml** - Full OpenAPI 3.1 specification
- **adr/** - Architecture Decision Records (ADRs)
  - `001-use-redis.md` - Why Redis for distributed state
  - `002-token-bucket.md` - Token bucket algorithm selection
  - `003-middleware-pattern.md` - Middleware integration approach
  - `004-prometheus-metrics.md` - Prometheus metrics collection

## 🏗️ Architecture Overview

The distributed rate limiter consists of:

1. **Rate Limiter Middleware/Service** - Stateless service that can be deployed as middleware, sidecar, or embedded library
2. **Redis Cluster** - Distributed state storage with 6-node cluster (3 master + 3 replica)
3. **Prometheus Metrics** - Comprehensive metrics collection with Grafana dashboards
4. **Admin API** - Real-time policy configuration and management

## 📊 Key Features

### Multiple Algorithms

| Algorithm | Use Case | Accuracy | Performance |
|-----------|----------|----------|-------------|
| Token Bucket | General API rate limiting | High | O(1) |
| Sliding Window | Strict rate enforcement | Very High | O(log n) |
| Fixed Window | High-volume, low-criticality | Medium | O(1) |

**Default:** Token bucket with burst capacity

### Core Capabilities

- **Distributed Rate Limiting** - Consistent limits across multiple instances
- **Context-Aware** - Rate limit by API key, user ID, IP address, or custom identifiers
- **Real-Time Configuration** - Update policies without restart
- **Multi-Tenant** - Separate policies per client tier
- **High Performance** - Sub-millisecond latency, 10K+ req/sec per instance
- **High Availability** - Redis cluster with automatic failover

## 🔑 Response Headers

All rate-limited responses include:

```
X-RateLimit-Limit: <max_requests>
X-RateLimit-Remaining: <requests_left>
X-RateLimit-Reset: <unix_timestamp>
Retry-After: <seconds_to_wait> (on 429 only)
```

## 📈 Monitoring

### Key Metrics

- `rate_limit_requests_total` - Total rate limit checks
- `rate_limit_decisions` - Allow/deny decisions by policy
- `rate_limit_tokens_remaining` - Current token bucket state
- `rate_limit_latency_seconds` - Redis operation latency histogram
- `rate_limit_errors_total` - Error occurrences by type

### Alerts

- High error rate (> 1% for 5 minutes)
- Redis connection failures
- P99 latency > 50ms
- Memory usage > 80%
- Denial rate anomalies

## 🚀 Deployment Options

### 1. Standalone Middleware Service
```
Client → Load Balancer → Rate Limiter Service → Application
```

### 2. Kubernetes Sidecar
```
┌────────────┐     ┌──────────────────┐
│  App Pod   │────▶│ Rate Limiter     │
│            │     │ Sidecar          │
└────────────┘     └──────────────────┘
```

### 3. Embedded Library
```
Application (with rate limiter library) → Redis
```

### 4. API Gateway Plugin
```
Client → API Gateway (with rate limiter plugin) → Application
```

## 🔧 Redis Configuration

**Cluster Setup:**
- 3 master nodes + 3 replica nodes
- Hash slot sharding on client ID
- AOF persistence (fsync every second)
- Memory policy: allkeys-lru
- Connection pool: 50 per instance

**Key Pattern:**
```
ratelimit:{client_id}:{policy_id}
```

## 📋 Next Steps

1. Review architecture and provide feedback
2. Approve ADRs and OpenAPI spec
3. Set up Redis cluster infrastructure
4. Implement core rate limiting engine
5. Build admin API endpoints
6. Integrate Prometheus metrics
7. Load testing and performance tuning
8. Security audit
9. Production rollout

## 📚 References

- [Redis Cluster Documentation](https://redis.io/docs/management/scaling/)
- [Rate Limiting Algorithms](https://konghq.com/blog/how-to-design-a-scalable-rate-limiting-algorithm)
- [Prometheus Best Practices](https://prometheus.io/docs/practices/)
- [OpenAPI 3.1 Specification](https://spec.openapis.org/oas/v3.1.0)

## 👥 Team

- **Architect:** Design and architecture
- **Backend Developer:** Implementation
- **DevOps Engineer:** Infrastructure and deployment
- **QA Engineer:** Testing and validation
- **Security Analyst:** Security review

---

*Last updated: 2026-04-10*
