package limiter

import (
	"sync"
	"time"

	"go.uber.org/zap"
)

// circuitBreaker implements circuit breaker pattern for Redis failures
type circuitBreaker struct {
	mu              sync.Mutex
	maxFailures     int
	failureCount    int
	timeout         time.Duration
	lastFailureTime time.Time
	state           string // "closed", "open", "half-open"
	logger          *zap.Logger
}

func newCircuitBreaker(maxFailures int, timeout time.Duration) *circuitBreaker {
	return &circuitBreaker{
		maxFailures: maxFailures,
		timeout:     timeout,
		state:       "closed",
		logger:      zap.NewNop(),
	}
}

func (cb *circuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	// Check if circuit should reset
	if cb.state == "open" && time.Since(cb.lastFailureTime) > cb.timeout {
		cb.state = "half-open"
		cb.failureCount = 0
		cb.logger.Info("Circuit breaker transitioning to half-open")
	}

	// Block requests if circuit is open
	if cb.state == "open" {
		return false
	}

	return true
}

func (cb *circuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == "half-open" {
		cb.state = "closed"
		cb.failureCount = 0
		cb.logger.Info("Circuit breaker closed")
	}
}

func (cb *circuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failureCount++
	cb.lastFailureTime = time.Now()

	if cb.failureCount >= cb.maxFailures {
		cb.state = "open"
		cb.logger.Warn("Circuit breaker opened",
			zap.Int("failure_count", cb.failureCount),
		)
	}
}

func (cb *circuitBreaker) GetState() string {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// memoryLimiter provides fallback in-memory rate limiting
type memoryLimiter struct {
	store   map[string]*bucketState
	mu      sync.RWMutex
	ttl     time.Duration
	logger  *zap.Logger
}

type bucketState struct {
	tokens      float64
	lastRefill  time.Time
	expiry      time.Time
}

func newMemoryLimiter(ttl time.Duration, logger *zap.Logger) *memoryLimiter {
	ml := &memoryLimiter{
		store:  make(map[string]*bucketState),
		ttl:    ttl,
		logger: logger.With(zap.String("component", "memory_limiter")),
	}

	// Start cleanup goroutine
	go ml.cleanupExpired()

	return ml
}

func (ml *memoryLimiter) Check(ctx context.Context, req *CheckRequest, policy *Policy) (*CheckResponse, error) {
	key := getRateLimitKey(req.ClientID, req.PolicyID)

	ml.mu.Lock()
	defer ml.mu.Unlock()

	now := time.Now()

	// Get or create bucket state
	state, exists := ml.store[key]
	if !exists {
		capacity := float64(policy.Capacity + policy.BurstCapacity)
		state = &bucketState{
			tokens:     capacity,
			lastRefill: now,
			expiry:     now.Add(ml.ttl),
		}
		ml.store[key] = state
	}

	// Refill tokens
	elapsed := now.Sub(state.lastRefill).Seconds()
	refillAmount := elapsed * policy.Rate
	capacity := float64(policy.Capacity + policy.BurstCapacity)
	state.tokens = min(capacity, state.tokens+refillAmount)
	state.lastRefill = now

	// Check if request allowed
	allowed := state.tokens >= 1.0
	if allowed {
		state.tokens -= 1.0
	}

	// Update expiry
	state.expiry = now.Add(ml.ttl)

	// Calculate reset time
	var resetAt int64
	if allowed {
		resetAt = now.Add(time.Duration(float64(policy.Capacity)/policy.Rate) * time.Second).Unix()
	} else {
		resetAt = now.Add(time.Duration(1.0/policy.Rate) * time.Second).Unix()
	}

	retryAfter := int(0)
	if !allowed {
		retryAfter = int(1.0 / policy.Rate)
	}

	return &CheckResponse{
		Allowed:         allowed,
		TokensRemaining: int(state.tokens),
		TokensCapacity:  int(capacity),
		ResetAt:         resetAt,
		RetryAfter:      retryAfter,
		PolicyID:        policy.ID,
		Algorithm:       policy.Algorithm,
		FromCache:       true,
	}, nil
}

func (ml *memoryLimiter) cleanupExpired() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		ml.mu.Lock()
		now := time.Now()
		for key, state := range ml.store {
			if now.After(state.expiry) {
				delete(ml.store, key)
			}
		}
		ml.mu.Unlock()
	}
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// metricsCollector collects and exposes Prometheus metrics
type metricsCollector struct {
	requestsTotal    *counter
	decisions        *counter
	tokensRemaining  *gauge
	latency          *histogram
	errors           *counter
}

func newMetricsCollector() *metricsCollector {
	return &metricsCollector{
		requestsTotal: newCounter(),
		decisions:     newCounter(),
		tokensRemaining: newGauge(),
		latency:       newHistogram(),
		errors:        newCounter(),
	}
}

func (m *metricsCollector) RecordCheck(clientID, policyID string, allowed bool, latency time.Duration) {
	m.requestsTotal.Inc(map[string]string{
		"client_id": clientID,
		"policy_id": policyID,
		"decision":  boolToString(allowed),
	})

	m.decisions.Inc(map[string]string{
		"client_id": clientID,
		"policy_id": policyID,
		"decision":  boolToString(allowed),
	})

	m.latency.Observe(latency.Seconds(), map[string]string{"operation": "check"})
}

func (m *metricsCollector) RecordDenied(clientID, policyID string) {
	m.decisions.Inc(map[string]string{
		"client_id": clientID,
		"policy_id": policyID,
		"decision":  "denied",
	})
}

func (m *metricsCollector) RecordError(errorType, operation string) {
	m.errors.Inc(map[string]string{
		"error_type": errorType,
		"operation":  operation,
	})
}

func boolToString(b bool) string {
	if b {
		return "allowed"
	}
	return "denied"
}

// Simple metric implementations (in production, use prometheus/client_golang)

type counter struct {
	values map[string]float64
	mu     sync.RWMutex
}

func newCounter() *counter {
	return &counter{values: make(map[string]float64)}
}

func (c *counter) Inc(labels map[string]string) {
	key := labelsToKey(labels)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key]++
}

func (c *counter) Add(value float64, labels map[string]string) {
	key := labelsToKey(labels)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] += value
}

func (c *counter) Get(labels map[string]string) float64 {
	key := labelsToKey(labels)
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.values[key]
}

type gauge struct {
	values map[string]float64
	mu     sync.RWMutex
}

func newGauge() *gauge {
	return &gauge{values: make(map[string]float64)}
}

func (g *gauge) Set(value float64, labels map[string]string) {
	key := labelsToKey(labels)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.values[key] = value
}

func (g *gauge) Inc(labels map[string]string) {
	key := labelsToKey(labels)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.values[key]++
}

func (g *gauge) Dec(labels map[string]string) {
	key := labelsToKey(labels)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.values[key]--
}

type histogram struct {
	observations map[string][]float64
	mu           sync.RWMutex
	buckets      []float64
}

func newHistogram() *histogram {
	return &histogram{
		observations: make(map[string][]float64),
		buckets: []float64{
			0.001, 0.005, 0.010, 0.025, 0.050,
			0.100, 0.250, 0.500, 1.000, 2.500,
			5.000, 10.000,
		},
	}
}

func (h *histogram) Observe(value float64, labels map[string]string) {
	key := labelsToKey(labels)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.observations[key] = append(h.observations[key], value)

	// Keep only last 1000 observations per key
	if len(h.observations[key]) > 1000 {
		h.observations[key] = h.observations[key][1:]
	}
}

func (h *histogram) GetBuckets(labels map[string]string) []float64 {
	return h.buckets
}

func labelsToKey(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}

	var key string
	for k, v := range labels {
		key += k + ":" + v + ","
	}
	return key[:len(key)-1]
}
