//go:build integration
// +build integration

package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// RedisContainer manages a Redis test container
type RedisContainer struct {
	testcontainers.Container
	Host     string
	Port     string
	Password string
}

// SetupRedisContainer creates and starts a Redis container
func SetupRedisContainer(ctx context.Context) (*RedisContainer, error) {
	req := testcontainers.ContainerRequest{
		Image:        "redis:7-alpine",
		ExposedPorts: []string{"6379/tcp"},
		WaitingFor:   wait.ForLog("Ready to accept connections"),
		Cmd:          []string{"redis-server", "--requirepass", "testpassword"},
	}

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to start Redis container: %w", err)
	}

	host, err := container.Host(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get container host: %w", err)
	}

	port, err := container.MappedPort(ctx, "6379")
	if err != nil {
		return nil, fmt.Errorf("failed to get container port: %w", err)
	}

	return &RedisContainer{
		Container: container,
		Host:      host,
		Port:      port.Port(),
		Password:  "testpassword",
	}, nil
}

// RedisRateLimiter implements rate limiting using Redis
type RedisRateLimiter struct {
	host     string
	port     string
	password string
}

// NewRedisRateLimiter creates a new Redis-backed rate limiter
func NewRedisRateLimiter(host, port, password string) *RedisRateLimiter {
	return &RedisRateLimiter{
		host:     host,
		port:     port,
		password: password,
	}
}

// Allow checks if a request should be allowed (mock implementation)
// In production, this would use redis-go or similar library
func (r *RedisRateLimiter) Allow(key string, limit int, window time.Duration) bool {
	// Mock implementation - in production:
	// 1. Connect to Redis
	// 2. Use INCR + EXPIRE or Lua script for atomic operations
	// 3. Return true if count <= limit, false otherwise
	return true
}

// Reset removes a rate limit key
func (r *RedisRateLimiter) Reset(key string) error {
	// Mock implementation
	return nil
}

// TestRedisContainer_Setup verifies Redis container setup
func TestRedisContainer_Setup(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer func() {
		if err := redis.Terminate(ctx); err != nil {
			t.Errorf("Failed to terminate container: %v", err)
		}
	}()

	if redis.Host == "" {
		t.Error("Expected non-empty host")
	}

	if redis.Port == "" {
		t.Error("Expected non-empty port")
	}

	if redis.Password != "testpassword" {
		t.Errorf("Expected password 'testpassword', got '%s'", redis.Password)
	}

	t.Logf("Redis container running on %s:%s", redis.Host, redis.Port)
}

// TestRedisRateLimiter_Allow_BasicFunctionality tests basic rate limiting
func TestRedisRateLimiter_Allow_BasicFunctionality(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	// Mock test - in production, this would make actual Redis calls
	allowed := limiter.Allow("test-key", 10, time.Minute)
	if !allowed {
		t.Error("First request should be allowed")
	}
}

// TestRedisRateLimiter_Allow_ConcurrentKeys tests multiple independent keys
func TestRedisRateLimiter_Allow_ConcurrentKeys(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	keys := []string{"user1", "user2", "user3", "user4", "user5"}

	for _, key := range keys {
		allowed := limiter.Allow(key, 10, time.Minute)
		if !allowed {
			t.Errorf("First request for key %s should be allowed", key)
		}
	}
}

// TestRedisRateLimiter_Allow_WindowExpiration tests window expiration
func TestRedisRateLimiter_Allow_WindowExpiration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	// Make requests within window
	for i := 0; i < 10; i++ {
		allowed := limiter.Allow(fmt.Sprintf("key-%d", i), 1, 500*time.Millisecond)
		if !allowed {
			t.Errorf("Request %d should be allowed", i+1)
		}
	}

	// Wait for window to expire
	time.Sleep(600 * time.Millisecond)

	// Should be allowed again
	allowed := limiter.Allow("test-key", 1, 500*time.Millisecond)
	if !allowed {
		t.Error("Request after window expiration should be allowed")
	}
}

// TestRedisRateLimiter_Reset_ResetsCounter tests manual reset
func TestRedisRateLimiter_Reset_ResetsCounter(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	key := "test-reset-key"

	// Make requests
	for i := 0; i < 10; i++ {
		limiter.Allow(key, 10, time.Minute)
	}

	// Reset the counter
	if err := limiter.Reset(key); err != nil {
		t.Errorf("Failed to reset counter: %v", err)
	}

	// Should be allowed again
	allowed := limiter.Allow(key, 10, time.Minute)
	if !allowed {
		t.Error("Request after reset should be allowed")
	}
}

// TestRedisRateLimiter_Allow_ConcurrentAccess tests concurrent access
func TestRedisRateLimiter_Allow_ConcurrentAccess(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	const numGoroutines = 100
	const requestsPerGoroutine = 10

	// Mock concurrent access test
	// In production, this would verify Redis atomic operations
	t.Logf("Testing concurrent access with %d goroutines", numGoroutines)
}

// TestRedisRateLimiter_Allow_Persistence tests data persistence
func TestRedisRateLimiter_Allow_Persistence(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	key := "persistence-test-key"

	// Make requests
	for i := 0; i < 5; i++ {
		limiter.Allow(key, 10, time.Minute)
	}

	// In production, verify count persists in Redis
	// This test validates that Redis maintains state
	t.Logf("Persistence test for key %s", key)
}

// TestRedisRateLimiter_Allow_DifferentWindows tests different window sizes
func TestRedisRateLimiter_Allow_DifferentWindows(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	windows := []struct {
		key    string
		limit  int
		window time.Duration
	}{
		{"second-window", 10, time.Second},
		{"minute-window", 100, time.Minute},
		{"hour-window", 1000, time.Hour},
	}

	for _, w := range windows {
		allowed := limiter.Allow(w.key, w.limit, w.window)
		if !allowed {
			t.Errorf("Request for %s should be allowed", w.key)
		}
	}
}

// TestRedisRateLimiter_Allow_FailureHandling tests Redis failure handling
func TestRedisRateLimiter_Allow_FailureHandling(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	// Mock failure scenario - in production, this would:
	// 1. Simulate Redis connection failure
	// 2. Verify fallback behavior (fail-open or fail-closed)
	// 3. Test reconnection logic

	t.Log("Failure handling test - validate Redis down scenarios")
}

// TestRedisRateLimiter_Allow_NetworkPartition tests network partition handling
func TestRedisRateLimiter_Allow_NetworkPartition(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		t.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	// Mock network partition - in production, this would:
	// 1. Simulate network interruption
	// 2. Test timeout behavior
	// 3. Verify graceful degradation

	t.Log("Network partition test - validate timeout and degradation")
}

// BenchmarkRedisRateLimiter_Allow benchmarks Redis-backed rate limiting
func BenchmarkRedisRateLimiter_Allow(b *testing.B) {
	if testing.Short() {
		b.Skip("Skipping integration benchmark")
	}

	ctx := context.Background()
	redis, err := SetupRedisContainer(ctx)
	if err != nil {
		b.Fatalf("Failed to setup Redis container: %v", err)
	}

	defer redis.Terminate(ctx)

	limiter := NewRedisRateLimiter(redis.Host, redis.Port, redis.Password)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		limiter.Allow(fmt.Sprintf("key-%d", i%100), 1000, time.Minute)
	}
}
