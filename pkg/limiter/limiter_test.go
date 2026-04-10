package limiter

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestTokenBucketAlgorithm(t *testing.T) {
	// Skip if Redis not available
	redisClient := getTestRedisClient(t)
	if redisClient == nil {
		t.Skip("Redis not available")
	}

	logger := zap.NewNop()
	config := &Config{
		DefaultAlgorithm:  TokenBucket,
		DefaultCapacity:   100,
		DefaultRate:       10.0,
		FallbackToMemory:  false,
		FallbackTTL:       5 * time.Minute,
		CheckTimeout:      200 * time.Millisecond,
	}

	limiter, err := New(redisClient, logger, config)
	require.NoError(t, err)
	defer limiter.Close()

	ctx := context.Background()

	// Create a test policy
	policy := &Policy{
		ID:          "test-token-bucket",
		Name:        "Test Token Bucket",
		Algorithm:   TokenBucket,
		Capacity:    10,
		Rate:        1.0, // 1 token per second
		Priority:    50,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	err = limiter.SetPolicy(ctx, policy)
	require.NoError(t, err)

	// Test rate limit checks
	req := &CheckRequest{
		ClientID: "test-client-1",
		PolicyID: policy.ID,
	}

	// First 10 requests should be allowed
	for i := 0; i < 10; i++ {
		resp, err := limiter.Check(ctx, req)
		require.NoError(t, err)
		assert.True(t, resp.Allowed, "Request %d should be allowed", i+1)
		assert.Equal(t, TokenBucket, resp.Algorithm)
		assert.GreaterOrEqual(t, resp.TokensRemaining, 0)
		assert.LessOrEqual(t, resp.TokensRemaining, 10)
	}

	// 11th request should be denied
	resp, err := limiter.Check(ctx, req)
	require.NoError(t, err)
	assert.False(t, resp.Allowed)
	assert.Equal(t, 0, resp.TokensRemaining)
	assert.Greater(t, resp.RetryAfter, 0)
}

func TestSlidingWindowAlgorithm(t *testing.T) {
	redisClient := getTestRedisClient(t)
	if redisClient == nil {
		t.Skip("Redis not available")
	}

	logger := zap.NewNop()
	config := &Config{
		DefaultAlgorithm:  SlidingWindow,
		FallbackToMemory:  false,
		FallbackTTL:       5 * time.Minute,
		CheckTimeout:      200 * time.Millisecond,
	}

	limiter, err := New(redisClient, logger, config)
	require.NoError(t, err)
	defer limiter.Close()

	ctx := context.Background()

	policy := &Policy{
		ID:          "test-sliding-window",
		Name:        "Test Sliding Window",
		Algorithm:   SlidingWindow,
		Limit:       5,
		Window:      60, // 1 minute window
		Priority:    50,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	err = limiter.SetPolicy(ctx, policy)
	require.NoError(t, err)

	req := &CheckRequest{
		ClientID: "test-client-2",
		PolicyID: policy.ID,
	}

	// First 5 requests should be allowed
	for i := 0; i < 5; i++ {
		resp, err := limiter.Check(ctx, req)
		require.NoError(t, err)
		assert.True(t, resp.Allowed, "Request %d should be allowed", i+1)
		assert.Equal(t, SlidingWindow, resp.Algorithm)
	}

	// 6th request should be denied
	resp, err := limiter.Check(ctx, req)
	require.NoError(t, err)
	assert.False(t, resp.Allowed)
	assert.Equal(t, 5, resp.TokensCapacity)
}

func TestFixedWindowAlgorithm(t *testing.T) {
	redisClient := getTestRedisClient(t)
	if redisClient == nil {
		t.Skip("Redis not available")
	}

	logger := zap.NewNop()
	config := &Config{
		DefaultAlgorithm:  FixedWindow,
		FallbackToMemory:  false,
		FallbackTTL:       5 * time.Minute,
		CheckTimeout:      200 * time.Millisecond,
	}

	limiter, err := New(redisClient, logger, config)
	require.NoError(t, err)
	defer limiter.Close()

	ctx := context.Background()

	policy := &Policy{
		ID:          "test-fixed-window",
		Name:        "Test Fixed Window",
		Algorithm:   FixedWindow,
		Limit:       10,
		Window:      60, // 1 minute window
		Priority:    50,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	err = limiter.SetPolicy(ctx, policy)
	require.NoError(t, err)

	req := &CheckRequest{
		ClientID: "test-client-3",
		PolicyID: policy.ID,
	}

	// First 10 requests should be allowed
	for i := 0; i < 10; i++ {
		resp, err := limiter.Check(ctx, req)
		require.NoError(t, err)
		assert.True(t, resp.Allowed)
		assert.Equal(t, FixedWindow, resp.Algorithm)
	}

	// 11th request should be denied
	resp, err := limiter.Check(ctx, req)
	require.NoError(t, err)
	assert.False(t, resp.Allowed)
}

func TestPolicyCRUD(t *testing.T) {
	redisClient := getTestRedisClient(t)
	if redisClient == nil {
		t.Skip("Redis not available")
	}

	logger := zap.NewNop()
	config := &Config{}
	limiter, err := New(redisClient, logger, config)
	require.NoError(t, err)
	defer limiter.Close()

	ctx := context.Background()

	// Create policy
	policy := &Policy{
		ID:          "test-policy-crud",
		Name:        "Test Policy CRUD",
		Description: "Testing policy CRUD operations",
		Algorithm:   TokenBucket,
		Capacity:    100,
		Rate:        10.0,
		Priority:    50,
		Enabled:     true,
		Metadata: map[string]interface{}{
			"tier":  "premium",
			"cost":  0.001,
		},
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	err = limiter.SetPolicy(ctx, policy)
	require.NoError(t, err)

	// Get policy
	retrieved, err := limiter.GetPolicy(ctx, policy.ID)
	require.NoError(t, err)
	assert.Equal(t, policy.ID, retrieved.ID)
	assert.Equal(t, policy.Name, retrieved.Name)
	assert.Equal(t, policy.Algorithm, retrieved.Algorithm)
	assert.Equal(t, policy.Capacity, retrieved.Capacity)
	assert.Equal(t, policy.Rate, retrieved.Rate)

	// Update policy
	policy.Name = "Updated Policy Name"
	policy.Capacity = 200
	policy.Rate = 20.0

	err = limiter.SetPolicy(ctx, policy)
	require.NoError(t, err)

	retrieved, err = limiter.GetPolicy(ctx, policy.ID)
	require.NoError(t, err)
	assert.Equal(t, "Updated Policy Name", retrieved.Name)
	assert.Equal(t, 200, retrieved.Capacity)
	assert.Equal(t, 20.0, retrieved.Rate)
	assert.Equal(t, 1, retrieved.Version) // Version should be incremented

	// List policies
	policies, err := limiter.ListPolicies(ctx, PolicyFilter{})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(policies), 1)

	// Delete policy
	err = limiter.DeletePolicy(ctx, policy.ID)
	require.NoError(t, err)

	_, err = limiter.GetPolicy(ctx, policy.ID)
	assert.Error(t, err)
}

func TestBatchCheck(t *testing.T) {
	redisClient := getTestRedisClient(t)
	if redisClient == nil {
		t.Skip("Redis not available")
	}

	logger := zap.NewNop()
	config := &Config{}

	limiter, err := New(redisClient, logger, config)
	require.NoError(t, err)
	defer limiter.Close()

	ctx := context.Background()

	// Create policies
	policy1 := &Policy{
		ID:          "test-batch-1",
		Name:        "Test Batch 1",
		Algorithm:   TokenBucket,
		Capacity:    10,
		Rate:        1.0,
		Priority:    50,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	policy2 := &Policy{
		ID:          "test-batch-2",
		Name:        "Test Batch 2",
		Algorithm:   TokenBucket,
		Capacity:    5,
		Rate:        0.5,
		Priority:    50,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	err = limiter.SetPolicy(ctx, policy1)
	require.NoError(t, err)
	err = limiter.SetPolicy(ctx, policy2)
	require.NoError(t, err)

	// Create batch checks
	checks := []*CheckRequest{
		{PolicyID: policy1.ID},
		{PolicyID: policy2.ID},
		{PolicyID: policy1.ID},
	}

	results, err := limiter.BatchCheck(ctx, "test-batch-client", checks)
	require.NoError(t, err)
	assert.Len(t, results, 3)

	// All should be allowed initially
	for _, result := range results {
		assert.True(t, result.Allowed)
	}
}

func TestClientPolicies(t *testing.T) {
	redisClient := getTestRedisClient(t)
	if redisClient == nil {
		t.Skip("Redis not available")
	}

	logger := zap.NewNop()
	config := &Config{}

	limiter, err := New(redisClient, logger, config)
	require.NoError(t, err)
	defer limiter.Close()

	ctx := context.Background()

	// Create policies
	policy1 := &Policy{
		ID:          "test-client-1",
		Name:        "Test Client Policy 1",
		Algorithm:   TokenBucket,
		Capacity:    100,
		Rate:        10.0,
		Priority:    100,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	policy2 := &Policy{
		ID:          "test-client-2",
		Name:        "Test Client Policy 2",
		Algorithm:   TokenBucket,
		Capacity:    50,
		Rate:        5.0,
		Priority:    50,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	err = limiter.SetPolicy(ctx, policy1)
	require.NoError(t, err)
	err = limiter.SetPolicy(ctx, policy2)
	require.NoError(t, err)

	// Assign policies to client
	clientID := "test-client-123"
	policyIDs := []string{policy1.ID, policy2.ID}

	err = limiter.SetClientPolicies(ctx, clientID, policyIDs)
	require.NoError(t, err)

	// Get client policies
	policies, err := limiter.GetClientPolicies(ctx, clientID)
	require.NoError(t, err)
	assert.Len(t, policies, 2)

	// Verify order (by priority)
	assert.Equal(t, policy1.ID, policies[0].ID)
	assert.Equal(t, policy2.ID, policies[1].ID)
}

func TestReset(t *testing.T) {
	redisClient := getTestRedisClient(t)
	if redisClient == nil {
		t.Skip("Redis not available")
	}

	logger := zap.NewNop()
	config := &Config{}

	limiter, err := New(redisClient, logger, config)
	require.NoError(t, err)
	defer limiter.Close()

	ctx := context.Background()

	policy := &Policy{
		ID:          "test-reset",
		Name:        "Test Reset",
		Algorithm:   TokenBucket,
		Capacity:    5,
		Rate:        1.0,
		Priority:    50,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	err = limiter.SetPolicy(ctx, policy)
	require.NoError(t, err)

	req := &CheckRequest{
		ClientID: "test-reset-client",
		PolicyID: policy.ID,
	}

	// Use up all tokens
	for i := 0; i < 5; i++ {
		resp, err := limiter.Check(ctx, req)
		require.NoError(t, err)
		assert.True(t, resp.Allowed)
	}

	// Next request should be denied
	resp, err := limiter.Check(ctx, req)
	require.NoError(t, err)
	assert.False(t, resp.Allowed)

	// Reset rate limit
	err = limiter.Reset(ctx, req.ClientID, req.PolicyID)
	require.NoError(t, err)

	// Request should be allowed again
	resp, err = limiter.Check(ctx, req)
	require.NoError(t, err)
	assert.True(t, resp.Allowed)
	assert.Equal(t, 4, resp.TokensRemaining)
}

func TestMemoryFallback(t *testing.T) {
	logger := zap.NewNop()
	config := &Config{
		FallbackToMemory: true,
		FallbackTTL:       5 * time.Minute,
		CheckTimeout:      200 * time.Millisecond,
	}

	// Create limiter with nil Redis client (will use memory fallback)
	limiter := &limiter{
		logger:  logger,
		config:  config,
		policies: newPolicyStore(nil, logger),
		circuit: newCircuitBreaker(5, 30*time.Second),
		memory:  newMemoryLimiter(config.FallbackTTL, logger),
		metrics: newMetricsCollector(),
	}

	ctx := context.Background()

	policy := &Policy{
		ID:          "test-memory",
		Name:        "Test Memory Fallback",
		Algorithm:   TokenBucket,
		Capacity:    10,
		Rate:        1.0,
		Priority:    50,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	req := &CheckRequest{
		ClientID: "test-memory-client",
		PolicyID: policy.ID,
	}

	// Use memory limiter
	resp, err := limiter.memory.Check(ctx, req, policy)
	require.NoError(t, err)
	assert.True(t, resp.Allowed)
	assert.True(t, resp.FromCache)
}

func TestCircuitBreaker(t *testing.T) {
	cb := newCircuitBreaker(3, 5*time.Second)

	// Initially, circuit should be closed
	assert.True(t, cb.Allow())
	assert.Equal(t, "closed", cb.GetState())

	// Record failures
	cb.RecordFailure()
	assert.Equal(t, "closed", cb.GetState())

	cb.RecordFailure()
	assert.Equal(t, "closed", cb.GetState())

	cb.RecordFailure()
	assert.Equal(t, "open", cb.GetState())

	// Circuit should be open now
	assert.False(t, cb.Allow())

	// Wait for timeout
	time.Sleep(6 * time.Second)

	// Should transition to half-open
	assert.True(t, cb.Allow())
	assert.Equal(t, "half-open", cb.GetState())

	// Record success to close circuit
	cb.RecordSuccess()
	assert.Equal(t, "closed", cb.GetState())
}

// Helper function to get test Redis client
func getTestRedisClient(t *testing.T) *redis.Client {
	client := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0, // Use test DB
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil
	}

	return client
}
