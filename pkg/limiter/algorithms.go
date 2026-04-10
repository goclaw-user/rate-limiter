package limiter

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// checkTokenBucket implements token bucket algorithm
func (l *limiter) checkTokenBucket(ctx context.Context, req *CheckRequest, policy *Policy) (*CheckResponse, error) {
	key := getRateLimitKey(req.ClientID, req.PolicyID)

	// Calculate effective capacity (including burst)
	capacity := float64(policy.Capacity + policy.BurstCapacity)
	rate := policy.Rate * 1000.0 // Convert to per millisecond
	now := time.Now().UnixMilli()

	// Execute Lua script
	result, err := l.redis.Eval(ctx, tokenBucketScript, []string{key}, capacity, rate, now, 1).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to execute token bucket script: %w", err)
	}

	// Parse result
	results, ok := result.([]interface{})
	if !ok || len(results) != 2 {
		return nil, fmt.Errorf("invalid script result format")
	}

	allowed := results[0].(int64) == 1
	tokensRemaining := int(results[1].(int64))

	// Calculate reset time
	var resetAt int64
	if allowed {
		resetAt = now + int64(1000.0*capacity/rate)
	} else {
		resetAt = now + int64(1000.0/rate) // Time to refill 1 token
	}

	retryAfter := int(0)
	if !allowed {
		// Time to refill 1 token in seconds
		retryAfter = int(1000.0 / rate)
	}

	return &CheckResponse{
		Allowed:         allowed,
		TokensRemaining: tokensRemaining,
		TokensCapacity:  int(capacity),
		ResetAt:         resetAt / 1000, // Convert to seconds
		RetryAfter:      retryAfter,
		PolicyID:        policy.ID,
		Algorithm:       TokenBucket,
	}, nil
}

// checkSlidingWindow implements sliding window algorithm
func (l *limiter) checkSlidingWindow(ctx context.Context, req *CheckRequest, policy *Policy) (*CheckResponse, error) {
	key := getRateLimitKey(req.ClientID, req.PolicyID)
	now := float64(time.Now().UnixNano()) / 1e9 // Unix timestamp in seconds
	window := float64(policy.Window)
	limit := policy.Limit

	// Execute Lua script
	result, err := l.redis.Eval(ctx, slidingWindowScript, []string{key}, window, limit, now).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to execute sliding window script: %w", err)
	}

	// Parse result
	results, ok := result.([]interface{})
	if !ok || len(results) != 2 {
		return nil, fmt.Errorf("invalid script result format")
	}

	allowed := results[0].(int64) == 1
	count := int(results[1].(int64))

	retryAfter := int(0)
	if !allowed {
		// Estimate retry after based on oldest request in window
		oldest, err := l.redis.ZRange(ctx, key, 0, 0).Result()
		if err == nil && len(oldest) > 0 {
			// This is approximate - for precise timing, we'd need to track timestamps
			retryAfter = int(window)
		}
	}

	return &CheckResponse{
		Allowed:         allowed,
		TokensRemaining: limit - count,
		TokensCapacity:  limit,
		ResetAt:         int64(now + window),
		RetryAfter:      retryAfter,
		PolicyID:        policy.ID,
		Algorithm:       SlidingWindow,
	}, nil
}

// checkFixedWindow implements fixed window algorithm
func (l *limiter) checkFixedWindow(ctx context.Context, req *CheckRequest, policy *Policy) (*CheckResponse, error) {
	key := getRateLimitKey(req.ClientID, req.PolicyID)
	now := float64(time.Now().UnixNano()) / 1e9
	window := float64(policy.Window)
	limit := policy.Limit

	// Execute Lua script
	result, err := l.redis.Eval(ctx, fixedWindowScript, []string{key}, window, limit, now).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to execute fixed window script: %w", err)
	}

	// Parse result
	results, ok := result.([]interface{})
	if !ok || len(results) != 2 {
		return nil, fmt.Errorf("invalid script result format")
	}

	allowed := results[0].(int64) == 1
	count := int(results[1].(int64))

	// Calculate window reset time
	windowStart := int64(now / window)
	resetAt := int64((windowStart + 1) * window)

	retryAfter := int(0)
	if !allowed {
		retryAfter = int(resetAt - int64(now))
	}

	return &CheckResponse{
		Allowed:         allowed,
		TokensRemaining: limit - count,
		TokensCapacity:  limit,
		ResetAt:         resetAt,
		RetryAfter:      retryAfter,
		PolicyID:        policy.ID,
		Algorithm:       FixedWindow,
	}, nil
}

// policyStore manages policy storage in Redis
type policyStore struct {
	redis  *redis.Client
	logger *zap.Logger
}

func newPolicyStore(client *redis.Client, logger *zap.Logger) *policyStore {
	return &policyStore{
		redis:  client,
		logger: logger.With(zap.String("component", "policy_store")),
	}
}

func (s *policyStore) Get(ctx context.Context, policyID string) (*Policy, error) {
	key := s.getPolicyKey(policyID)

	data, err := s.redis.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to get policy: %w", err)
	}

	if len(data) == 0 {
		return nil, fmt.Errorf("policy not found: %s", policyID)
	}

	policy := &Policy{
		ID:          policyID,
		Name:        data["name"],
		Description: data["description"],
		Algorithm:   AlgorithmType(data["algorithm"]),
		Priority:    50,
		Enabled:     true,
		Metadata:    make(map[string]interface{}),
	}

	if cap, ok := data["capacity"]; ok && cap != "" {
		fmt.Sscanf(cap, "%d", &policy.Capacity)
	}
	if rate, ok := data["rate"]; ok && rate != "" {
		fmt.Sscanf(rate, "%f", &policy.Rate)
	}
	if limit, ok := data["limit"]; ok && limit != "" {
		fmt.Sscanf(limit, "%d", &policy.Limit)
	}
	if window, ok := data["window"]; ok && window != "" {
		fmt.Sscanf(window, "%d", &policy.Window)
	}
	if burst, ok := data["burst_capacity"]; ok && burst != "" {
		fmt.Sscanf(burst, "%d", &policy.BurstCapacity)
	}
	if priority, ok := data["priority"]; ok && priority != "" {
		fmt.Sscanf(priority, "%d", &policy.Priority)
	}
	if enabled, ok := data["enabled"]; ok && enabled != "" {
		fmt.Sscanf(enabled, "%t", &policy.Enabled)
	}
	if version, ok := data["version"]; ok && version != "" {
		fmt.Sscanf(version, "%d", &policy.Version)
	}

	if createdAt, ok := data["created_at"]; ok && createdAt != "" {
		policy.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	} else {
		policy.CreatedAt = time.Now()
	}

	if updatedAt, ok := data["updated_at"]; ok && updatedAt != "" {
		policy.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	} else {
		policy.UpdatedAt = time.Now()
	}

	return policy, nil
}

func (s *policyStore) Set(ctx context.Context, policy *Policy) error {
	if policy.ID == "" {
		return fmt.Errorf("policy_id is required")
	}

	now := time.Now()
	if policy.CreatedAt.IsZero() {
		policy.CreatedAt = now
	}
	policy.UpdatedAt = now
	policy.Version++

	key := s.getPolicyKey(policy.ID)

	data := map[string]interface{}{
		"name":        policy.Name,
		"description": policy.Description,
		"algorithm":   string(policy.Algorithm),
		"capacity":    policy.Capacity,
		"rate":        policy.Rate,
		"limit":       policy.Limit,
		"window":      policy.Window,
		"burst_capacity": policy.BurstCapacity,
		"priority":    policy.Priority,
		"enabled":     policy.Enabled,
		"version":     policy.Version,
		"created_at":  policy.CreatedAt.Format(time.RFC3339),
		"updated_at":  policy.UpdatedAt.Format(time.RFC3339),
	}

	// Store metadata as JSON if present
	if len(policy.Metadata) > 0 {
		// For simplicity, store key-value pairs as hash fields
		for k, v := range policy.Metadata {
			data["metadata."+k] = v
		}
	}

	if err := s.redis.HSet(ctx, key, data).Err(); err != nil {
		return fmt.Errorf("failed to set policy: %w", err)
	}

	s.logger.Info("Policy stored",
		zap.String("policy_id", policy.ID),
		zap.String("algorithm", string(policy.Algorithm)),
		zap.Int("version", policy.Version),
	)

	return nil
}

func (s *policyStore) Delete(ctx context.Context, policyID string) error {
	key := s.getPolicyKey(policyID)
	if err := s.redis.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("failed to delete policy: %w", err)
	}

	// Remove from client mappings
	pattern := fmt.Sprintf("ratelimit:client:*:policies")
	iter := s.redis.Scan(ctx, 0, pattern, 0).Iterator()
	for iter.Next(ctx) {
		clientKey := iter.Val()
		s.redis.ZRem(ctx, clientKey, policyID)
	}

	return nil
}

func (s *policyStore) List(ctx context.Context, filter PolicyFilter) ([]*Policy, error) {
	pattern := "ratelimit:policy:*"
	iter := s.redis.Scan(ctx, 0, pattern, 0).Iterator()

	var policies []*Policy
	for iter.Next(ctx) {
		key := iter.Val()
		policyID := key[len("ratelimit:policy:"):]

		policy, err := s.Get(ctx, policyID)
		if err != nil {
			s.logger.Warn("Failed to get policy while listing",
				zap.String("policy_id", policyID),
				zap.Error(err),
			)
			continue
		}

		// Apply filters
		if filter.Algorithm != "" && policy.Algorithm != filter.Algorithm {
			continue
		}
		if filter.Enabled != nil && policy.Enabled != *filter.Enabled {
			continue
		}

		policies = append(policies, policy)
	}

	if err := iter.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate policies: %w", err)
	}

	// Apply pagination
	total := len(policies)
	start := 0
	if filter.Page > 0 && filter.PageSize > 0 {
		start = (filter.Page - 1) * filter.PageSize
	}
	end := len(policies)
	if filter.PageSize > 0 {
		end = start + filter.PageSize
	}

	if start >= len(policies) {
		return []*Policy{}, nil
	}
	if end > len(policies) {
		end = len(policies)
	}

	return policies[start:end], nil
}

func (s *policyStore) GetClientPolicyIDs(ctx context.Context, clientID string) ([]string, error) {
	key := s.getClientPolicyKey(clientID)
	return s.redis.ZRange(ctx, key, 0, -1).Result()
}

func (s *policyStore) SetClientPolicies(ctx context.Context, clientID string, policyIDs []string) error {
	key := s.getClientPolicyKey(clientID)

	// Delete existing mappings
	if err := s.redis.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("failed to clear client policies: %w", err)
	}

	if len(policyIDs) == 0 {
		return nil
	}

	// Get priorities for policies
	pairs := make([]interface{}, 0, len(policyIDs)*2)
	for _, policyID := range policyIDs {
		policy, err := s.Get(ctx, policyID)
		if err != nil {
			s.logger.Warn("Failed to get policy priority",
				zap.String("policy_id", policyID),
				zap.Error(err),
			)
			continue
		}
		pairs = append(pairs, policyID, policy.Priority)
	}

	if len(pairs) == 0 {
		return nil
	}

	if err := s.redis.ZAdd(ctx, key, pairs...).Err(); err != nil {
		return fmt.Errorf("failed to set client policies: %w", err)
	}

	return nil
}

func (s *policyStore) getPolicyKey(policyID string) string {
	return fmt.Sprintf("ratelimit:policy:%s", policyID)
}

func (s *policyStore) getClientPolicyKey(clientID string) string {
	return fmt.Sprintf("ratelimit:client:%s:policies", clientID)
}
