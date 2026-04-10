package limiter

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// AlgorithmType defines the rate limiting algorithm
type AlgorithmType string

const (
	TokenBucket   AlgorithmType = "token_bucket"
	SlidingWindow AlgorithmType = "sliding_window"
	FixedWindow   AlgorithmType = "fixed_window"
)

// Policy represents a rate limit policy
type Policy struct {
	ID            string                 `json:"policy_id" yaml:"policy_id"`
	Name          string                 `json:"name" yaml:"name"`
	Description   string                 `json:"description,omitempty" yaml:"description,omitempty"`
	Algorithm     AlgorithmType          `json:"algorithm" yaml:"algorithm"`
	Capacity      int                    `json:"capacity,omitempty" yaml:"capacity,omitempty"`
	Rate          float64                `json:"rate,omitempty" yaml:"rate,omitempty"`
	Limit         int                    `json:"limit,omitempty" yaml:"limit,omitempty"`
	Window        int                    `json:"window,omitempty" yaml:"window,omitempty"`
	BurstCapacity int                    `json:"burst_capacity,omitempty" yaml:"burst_capacity,omitempty"`
	Priority      int                    `json:"priority" yaml:"priority"`
	Enabled       bool                   `json:"enabled" yaml:"enabled"`
	Metadata      map[string]interface{} `json:"metadata,omitempty" yaml:"metadata,omitempty"`
	Version       int                    `json:"version,omitempty" yaml:"version,omitempty"`
	CreatedAt     time.Time              `json:"created_at" yaml:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at" yaml:"updated_at"`
}

// CheckRequest represents a rate limit check request
type CheckRequest struct {
	ClientID  string                 `json:"client_id"`
	PolicyID  string                 `json:"policy_id"`
	Context   map[string]interface{} `json:"context,omitempty"`
	Timestamp int64                  `json:"timestamp,omitempty"`
}

// CheckResponse represents a rate limit check response
type CheckResponse struct {
	Allowed          bool          `json:"allowed"`
	TokensRemaining  int           `json:"tokens_remaining"`
	TokensCapacity   int           `json:"tokens_capacity"`
	ResetAt          int64         `json:"reset_at"`
	RetryAfter       int           `json:"retry_after"`
	PolicyID         string        `json:"policy_id"`
	Algorithm        AlgorithmType `json:"algorithm"`
	Latency          time.Duration `json:"latency,omitempty"`
	FromCache        bool          `json:"from_cache,omitempty"`
}

// Limiter interface defines rate limiting operations
type Limiter interface {
	Check(ctx context.Context, req *CheckRequest) (*CheckResponse, error)
	BatchCheck(ctx context.Context, clientID string, checks []*CheckRequest) ([]*CheckResponse, error)
	GetPolicy(ctx context.Context, policyID string) (*Policy, error)
	SetPolicy(ctx context.Context, policy *Policy) error
	DeletePolicy(ctx context.Context, policyID string) error
	ListPolicies(ctx context.Context, filter PolicyFilter) ([]*Policy, error)
	GetClientPolicies(ctx context.Context, clientID string) ([]*Policy, error)
	SetClientPolicies(ctx context.Context, clientID string, policyIDs []string) error
	Reset(ctx context.Context, clientID string, policyID string) error
	Close() error
}

// PolicyFilter for listing policies
type PolicyFilter struct {
	Algorithm AlgorithmType
	Enabled   *bool
	Page      int
	PageSize  int
}

// Config holds limiter configuration
type Config struct {
	DefaultAlgorithm  AlgorithmType
	DefaultCapacity   int
	DefaultRate       float64
	DefaultWindow     int
	FallbackToMemory  bool
	FallbackTTL       time.Duration
	CheckTimeout      time.Duration
}

// limiter implements the Limiter interface
type limiter struct {
	redis    *redis.Client
	logger   *zap.Logger
	config   *Config
	policies *policyStore
	circuit  *circuitBreaker
	memory   *memoryLimiter
	metrics  *metricsCollector
}

// New creates a new rate limiter
func New(client *redis.Client, logger *zap.Logger, config *Config) (Limiter, error) {
	if client == nil {
		return nil, fmt.Errorf("redis client cannot be nil")
	}

	l := &limiter{
		redis:   client,
		logger:  logger.With(zap.String("component", "limiter")),
		config:  config,
		policies: newPolicyStore(client, logger),
		circuit: newCircuitBreaker(5, 30*time.Second),
		memory:  newMemoryLimiter(config.FallbackTTL, logger),
		metrics: newMetricsCollector(),
	}

	// Load Lua scripts
	if err := l.loadScripts(); err != nil {
		return nil, fmt.Errorf("failed to load Lua scripts: %w", err)
	}

	logger.Info("Rate limiter initialized",
		zap.String("default_algorithm", string(config.DefaultAlgorithm)),
		zap.Bool("fallback_to_memory", config.FallbackToMemory),
	)

	return l, nil
}

// Check performs a rate limit check
func (l *limiter) Check(ctx context.Context, req *CheckRequest) (*CheckResponse, error) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, l.config.CheckTimeout)
	defer cancel()

	// Validate request
	if err := validateCheckRequest(req); err != nil {
		return nil, err
	}

	// Get policy
	policy, err := l.policies.Get(ctx, req.PolicyID)
	if err != nil {
		return nil, fmt.Errorf("failed to get policy: %w", err)
	}

	if !policy.Enabled {
		// Policy disabled, allow all requests
		return &CheckResponse{
			Allowed:          true,
			TokensRemaining:  policy.Capacity,
			TokensCapacity:   policy.Capacity,
			ResetAt:          time.Now().Add(time.Duration(policy.Window) * time.Second).Unix(),
			RetryAfter:       0,
			PolicyID:         policy.ID,
			Algorithm:        policy.Algorithm,
			Latency:          time.Since(start),
		}, nil
	}

	// Check circuit breaker
	if !l.circuit.Allow() {
		l.logger.Warn("Redis circuit breaker open, falling back to memory",
			zap.String("client_id", req.ClientID),
			zap.String("policy_id", req.PolicyID),
		)
		if l.config.FallbackToMemory {
			resp, err := l.memory.Check(ctx, req, policy)
			if err != nil {
				return nil, err
			}
			resp.FromCache = true
			resp.Latency = time.Since(start)
			return resp, nil
		}
	}

	// Perform algorithm-specific check
	var resp *CheckResponse
	switch policy.Algorithm {
	case TokenBucket:
		resp, err = l.checkTokenBucket(ctx, req, policy)
	case SlidingWindow:
		resp, err = l.checkSlidingWindow(ctx, req, policy)
	case FixedWindow:
		resp, err = l.checkFixedWindow(ctx, req, policy)
	default:
		resp, err = l.checkTokenBucket(ctx, req, policy) // Default fallback
	}

	if err != nil {
		l.circuit.RecordFailure()
		l.logger.Error("Rate limit check failed",
			zap.String("client_id", req.ClientID),
			zap.String("policy_id", req.PolicyID),
			zap.Error(err),
		)
		if l.config.FallbackToMemory {
			resp, err = l.memory.Check(ctx, req, policy)
			if err != nil {
				return nil, err
			}
			resp.FromCache = true
			resp.Latency = time.Since(start)
			return resp, nil
		}
		return nil, err
	}

	l.circuit.RecordSuccess()
	resp.Latency = time.Since(start)

	// Record metrics
	l.metrics.RecordCheck(req.ClientID, policy.ID, resp.Allowed, resp.Latency)
	if !resp.Allowed {
		l.metrics.RecordDenied(req.ClientID, policy.ID)
	}

	return resp, nil
}

// BatchCheck performs multiple rate limit checks
func (l *limiter) BatchCheck(ctx context.Context, clientID string, checks []*CheckRequest) ([]*CheckResponse, error) {
	responses := make([]*CheckResponse, len(checks))

	for i, check := range checks {
		check.ClientID = clientID
		resp, err := l.Check(ctx, check)
		if err != nil {
			// Return partial results on error
			responses[i] = &CheckResponse{
				Allowed:   false,
				PolicyID:  check.PolicyID,
				Algorithm: TokenBucket,
			}
			continue
		}
		responses[i] = resp
	}

	return responses, nil
}

// GetPolicy retrieves a policy
func (l *limiter) GetPolicy(ctx context.Context, policyID string) (*Policy, error) {
	return l.policies.Get(ctx, policyID)
}

// SetPolicy creates or updates a policy
func (l *limiter) SetPolicy(ctx context.Context, policy *Policy) error {
	return l.policies.Set(ctx, policy)
}

// DeletePolicy removes a policy
func (l *limiter) DeletePolicy(ctx context.Context, policyID string) error {
	return l.policies.Delete(ctx, policyID)
}

// ListPolicies lists all policies with optional filtering
func (l *limiter) ListPolicies(ctx context.Context, filter PolicyFilter) ([]*Policy, error) {
	return l.policies.List(ctx, filter)
}

// GetClientPolicies retrieves policies for a client
func (l *limiter) GetClientPolicies(ctx context.Context, clientID string) ([]*Policy, error) {
	policyIDs, err := l.policies.GetClientPolicyIDs(ctx, clientID)
	if err != nil {
		return nil, err
	}

	policies := make([]*Policy, 0, len(policyIDs))
	for _, policyID := range policyIDs {
		policy, err := l.policies.Get(ctx, policyID)
		if err != nil {
			l.logger.Warn("Failed to get client policy",
				zap.String("client_id", clientID),
				zap.String("policy_id", policyID),
				zap.Error(err),
			)
			continue
		}
		policies = append(policies, policy)
	}

	return policies, nil
}

// SetClientPolicies assigns policies to a client
func (l *limiter) SetClientPolicies(ctx context.Context, clientID string, policyIDs []string) error {
	return l.policies.SetClientPolicies(ctx, clientID, policyIDs)
}

// Reset resets the rate limit state for a client
func (l *limiter) Reset(ctx context.Context, clientID string, policyID string) error {
	key := getRateLimitKey(clientID, policyID)
	return l.redis.Del(ctx, key).Err()
}

// Close closes the limiter
func (l *limiter) Close() error {
	l.logger.Info("Closing rate limiter")
	return l.redis.Close()
}

// validateCheckRequest validates a check request
func validateCheckRequest(req *CheckRequest) error {
	if req == nil {
		return fmt.Errorf("request cannot be nil")
	}
	if req.ClientID == "" {
		return fmt.Errorf("client_id is required")
	}
	if req.PolicyID == "" {
		return fmt.Errorf("policy_id is required")
	}
	return nil
}

// getRateLimitKey generates the Redis key for rate limit state
func getRateLimitKey(clientID string, policyID string) string {
	return fmt.Sprintf("ratelimit:%s:%s", clientID, policyID)
}

// Lua scripts
const (
	tokenBucketScript = `
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])

local info = redis.call('HMGET', key, 'tokens', 'last_refill')
local current_tokens = tonumber(info[1]) or capacity
local last_refill = tonumber(info[2]) or now

local elapsed = now - last_refill
local refill_amount = elapsed * rate / 1000.0
local new_tokens = math.min(capacity, current_tokens + refill_amount)

local allowed = new_tokens >= requested
local updated_tokens = allowed and (new_tokens - requested) or new_tokens

redis.call('HMSET', key, 'tokens', updated_tokens, 'last_refill', now)
redis.call('EXPIRE', key, math.ceil(capacity/rate) + 1)

return {allowed and 1 or 0, math.floor(updated_tokens)}
`

	slidingWindowScript = `
local key = KEYS[1]
local window = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
local now = tonumber(ARGV[3])

redis.call('ZREMRANGEBYSCORE', key, '-inf', now - window)
local count = redis.call('ZCARD', key)

local allowed = count < limit
if allowed then
	redis.call('ZADD', key, now, now)
	redis.call('EXPIRE', key, window)
end

return {allowed and 1 or 0, count + (allowed and 1 or 0)}
`

	fixedWindowScript = `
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

return {allowed and 1 or 0, count + (allowed and 1 or 0)}
`
)

// loadScripts loads Lua scripts into Redis
func (l *limiter) loadScripts() error {
	// Scripts will be loaded on demand
	return nil
}
