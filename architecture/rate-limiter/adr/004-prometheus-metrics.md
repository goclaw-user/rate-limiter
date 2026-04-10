# ADR-004: Use Prometheus for Metrics Collection

**Status:** Accepted  
**Date:** 2026-04-10  
**Context:** Rate Limiter Architecture Design

## Context

We need to collect and expose metrics for the rate limiter to monitor performance, track usage patterns, and enable alerting. The metrics system must integrate with existing observability infrastructure.

## Decision

**Use Prometheus for metrics collection with Grafana for visualization and alerting.**

## Alternatives Considered

### 1. StatsD / Graphite
**Concept:** UDP-based metrics aggregation with time-series database.

**Pros:**
- Simple protocol (UDP, fire-and-forget)
- Low overhead for applications
- Mature ecosystem
- Works with any language

**Cons:**
- No built-in service discovery
- Limited query capabilities
- Less modern query language
- UDP reliability issues (packet loss)
- No automatic retention management
- Older architecture (pre-cloud-native)

**Verdict:** Rejected - Prometheus is more suitable for modern cloud-native stacks

### 2. InfluxDB
**Concept:** Time-series database with Flux query language.

**Pros:**
- Purpose-built for time-series data
- High write throughput
- Flux is powerful query language
- Built-in downsampling

**Cons:**
- More complex to operate
- Heavier resource requirements
- Smaller ecosystem than Prometheus
- Less integration with Kubernetes
- Cost at scale (enterprise features)

**Verdict:** Overkill for our metrics needs

### 3. CloudWatch Metrics
**Concept:** AWS-native metrics service.

**Pros:**
- No infrastructure to manage
- AWS-native integration
- Good alerting capabilities
- Built-in dashboards

**Cons:**
- Vendor lock-in
- Custom metrics cost at scale
- Limited query capabilities
- Higher latency
- Not open-source friendly

**Verdict:** Not suitable for multi-cloud or open-source deployments

### 4. OpenTelemetry with Prometheus Backend
**Concept:** Use OpenTelemetry SDKs for instrumentation, Prometheus for storage.

**Pros:**
- Vendor-agnostic instrumentation
- Future-proof (can switch backends)
- Rich instrumentation capabilities
- Community-driven
- Supports multiple exporters

**Cons:**
- Additional abstraction layer
- More complex setup
- May be overkill for simple metrics
- Learning curve for OTel concepts

**Verdict:** Good choice, but simpler to start with direct Prometheus client

### 5. Prometheus (Selected)
**Concept:** Pull-based monitoring with time-series database and powerful query language.

**Pros:**
- Cloud-native (Kubernetes-native)
- Pull model (no firehose of data)
- Service discovery integration
- PromQL is powerful and expressive
- Large ecosystem and community
- Built-in alerting (Alertmanager)
- Excellent Grafana integration
- Open source and mature
- Easy to operate
- Multi-dimensional data model
- Automatic retention management

**Cons:**
- Pull model requires service discovery or static targets
- Not ideal for high-cardinality metrics
- Storage growth monitoring required
- Long-term storage needs Thanos/Cortex

**Verdict:** Accepted - best fit for our cloud-native infrastructure

## Why Prometheus Fits Rate Limiting

### 1. Multi-Dimensional Data Model

Rate limiting metrics have natural dimensions:
- `client_id`: Who is being limited?
- `policy_id`: Which policy applies?
- `decision`: Allowed or denied?
- `algorithm`: Token bucket vs sliding window

PromQL makes this easy:
```promql
# Allow/deny ratio per policy
sum(rate(rate_limit_decisions{decision="allowed"}[5m])) by (policy_id)
/
sum(rate(rate_limit_decisions[5m])) by (policy_id)

# Top 10 clients by denied requests
topk(10, sum(rate(rate_limit_decisions{decision="denied"}[1h])) by (client_id))
```

### 2. Pull Model Aligns with Service Discovery

Rate limiter instances register with service discovery (Consul, Kubernetes API). Prometheus auto-discovers targets:
```yaml
scrape_configs:
  - job_name: 'rate-limiter'
    kubernetes_sd_configs:
      - role: pod
    relabel_configs:
      - source_labels: [__meta_kubernetes_pod_label_app]
        regex: rate-limiter
        action: keep
```

### 3. Histograms for Latency Distribution

We need to understand Redis operation latency distribution:
```promql
# P99 latency for rate checks
histogram_quantile(0.99, 
  rate(rate_limit_latency_seconds_bucket[5m])
)
```

### 4. Counter Semantics Fit Rate Limiting

Counters for total requests, allows, denials:
```promql
# Requests per second
rate(rate_limit_requests_total[1m])

# Denial rate per client
rate(rate_limit_decisions{decision="denied"}[5m]) by (client_id)
```

### 5. Alerting for Operational Issues

Built-in Alertmanager with routing:
```yaml
groups:
  - name: rate-limiter
    rules:
      - alert: HighErrorRate
        expr: rate(rate_limit_errors_total[5m]) > 0.01
        for: 5m
        
      - alert: HighDenialRate
        expr: |
          sum(rate(rate_limit_decisions{decision="denied"}[5m])) 
          / sum(rate(rate_limit_decisions[5m])) > 0.5
        for: 10m
        
      - alert: RedisLatencyHigh
        expr: |
          histogram_quantile(0.99, 
            rate(rate_limit_latency_seconds_bucket[5m])
          ) > 0.05
        for: 5m
```

## Metrics Specification

### Core Metrics

```go
var (
    // Total rate limit checks
    rateLimitRequestsTotal = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "rate_limit_requests_total",
            Help: "Total number of rate limit checks",
        },
        []string{"client_id", "policy_id", "decision"},
    )
    
    // Decision breakdown
    rateLimitDecisions = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "rate_limit_decisions",
            Help: "Rate limit decisions (allow/deny)",
        },
        []string{"client_id", "policy_id", "decision"},
    )
    
    // Current tokens remaining
    rateLimitTokensRemaining = promauto.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "rate_limit_tokens_remaining",
            Help: "Current tokens remaining in bucket",
        },
        []string{"client_id", "policy_id"},
    )
    
    // Latency histogram
    rateLimitLatency = promauto.NewHistogramVec(
        prometheus.HistogramOpts{
            Name:    "rate_limit_latency_seconds",
            Help:    "Rate check latency",
            Buckets: prometheus.ExponentialBuckets(0.0001, 2, 10), // 0.1ms to 50ms
        },
        []string{"operation"},
    )
    
    // Errors
    rateLimitErrors = promauto.NewCounterVec(
        prometheus.CounterOpts{
            Name: "rate_limit_errors_total",
            Help: "Rate limiter errors",
        },
        []string{"error_type", "operation"},
    )
)
```

### Usage Example

```go
func (r *RateLimiter) Check(ctx context.Context, clientID string, policy *Policy) (*Result, error) {
    start := time.Now()
    
    // ... rate limit logic ...
    
    duration := time.Since(start).Seconds()
    
    // Record metrics
    rateLimitLatency.WithLabelValues("check").Observe(duration)
    rateLimitRequestsTotal.WithLabelValues(clientID, policy.ID, "allowed").Inc()
    rateLimitTokensRemaining.WithLabelValues(clientID, policy.ID).Set(float64(tokens))
    
    return result, nil
}
```

### Exposing Metrics

HTTP endpoint at `/metrics`:
```go
http.Handle("/metrics", promhttp.Handler())
http.ListenAndServe(":9090", nil)
```

## Grafana Dashboards

### Key Panels

1. **Request Rate:** RPS by policy, by client
2. **Allow/Deny Ratio:** Percentage of denied requests
3. **Token Distribution:** Current tokens per client
4. **Latency:** P50, P95, P99 latency
5. **Error Rate:** Errors by type
6. **Top Consumers:** Top 10 clients by request count
7. **Redis Health:** Connection pool, latency, errors

### Example Queries

```promql
# Request rate per policy (last 5m)
sum(rate(rate_limit_requests_total[5m])) by (policy_id)

# Denial rate by client (last hour)
sum(rate(rate_limit_decisions{decision="denied"}[1h])) by (client_id)

# P99 latency
histogram_quantile(0.99, 
  rate(rate_limit_latency_seconds_bucket[5m])
)

# Error rate
rate(rate_limit_errors_total[5m])

# Tokens remaining (top 20 clients)
topk(20, rate_limit_tokens_remaining)
```

## Alerting Strategy

### Critical Alerts

1. **High Error Rate**: Rate limit errors > 1% for 5m
2. **Redis Connection Failure**: Cannot connect to Redis > 30s
3. **P99 Latency Spike**: P99 latency > 50ms for 10m
4. **Denial Rate Anomaly**: Denial rate > 50% for 10m

### Warning Alerts

1. **High Denial Rate**: Denial rate > 10% for 5m
2. **Token Exhaustion**: Multiple clients with 0 tokens
3. **Memory Usage**: Redis memory > 80%

### Operational Alerts

1. **Policy Update Failure**: Failed to update policy
2. **Metrics Export Failure**: Prometheus scrape failure
3. **Version Mismatch**: Different versions across instances

## Long-Term Storage

For longer retention (> 15 days), integrate with:
- **Thanos**: Global query view across Prometheus instances
- **Cortex**: Scalable Prometheus-as-a-service
- **VictoriaMetrics**: High-performance long-term storage

## Consequences

### Positive
- Cloud-native monitoring
- Powerful query capabilities
- Excellent Kubernetes integration
- Rich ecosystem (Grafana, Alertmanager)
- Open source and mature
- Built-in alerting
- Multi-dimensional metrics

### Negative
- Pull model requires service discovery
- Not ideal for very high cardinality
- Long-term storage needs additional components
- Learning curve for PromQL

### Mitigations
- Use service discovery for target registration
- Label cardinality limits (max 10 dimensions)
- Use Thanos/Cortex for long-term storage
- Document common PromQL queries
- Pre-built Grafana dashboards

## Related Decisions

- ADR-001: Use Redis (Redis metrics collected)
- ADR-002: Token Bucket (Algorithm metrics tracked)
- ADR-003: Middleware Pattern (Middleware emits metrics)

## References

- Prometheus Best Practices: https://prometheus.io/docs/practices/
- PromQL Cheatsheet: https://promlabs.com/promql-cheat-sheet/
- Grafana Dashboards: https://grafana.com/grafana/dashboards/
