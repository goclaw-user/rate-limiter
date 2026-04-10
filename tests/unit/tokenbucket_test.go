package unit

import (
	"sync"
	"testing"
	"time"
)

// TokenBucket implements the token bucket algorithm for rate limiting
type TokenBucket struct {
	capacity     int64
	tokens       int64
	refillRate   int64 // tokens per second
	lastRefill   time.Time
	mu           sync.Mutex
}

// NewTokenBucket creates a new token bucket
func NewTokenBucket(capacity, refillRate int64) *TokenBucket {
	now := time.Now()
	return &TokenBucket{
		capacity:   capacity,
		tokens:     capacity,
		refillRate: refillRate,
		lastRefill: now,
	}
}

// Allow checks if a request should be allowed
func (tb *TokenBucket) Allow() bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(tb.lastRefill).Seconds()

	// Refill tokens
	tokensToAdd := int64(elapsed * float64(tb.refillRate))
	tb.tokens += tokensToAdd
	if tb.tokens > tb.capacity {
		tb.tokens = tb.capacity
	}
	tb.lastRefill = now

	// Check if we have enough tokens
	if tb.tokens >= 1 {
		tb.tokens--
		return true
	}
	return false
}

// TestNewTokenBucket_InitialState verifies initial token bucket state
func TestNewTokenBucket_InitialState(t *testing.T) {
	capacity := int64(100)
	refillRate := int64(10)

	tb := NewTokenBucket(capacity, refillRate)

	tb.mu.Lock()
	defer tb.mu.Unlock()

	if tb.capacity != capacity {
		t.Errorf("Expected capacity %d, got %d", capacity, tb.capacity)
	}

	if tb.tokens != capacity {
		t.Errorf("Expected initial tokens %d, got %d", capacity, tb.tokens)
	}

	if tb.refillRate != refillRate {
		t.Errorf("Expected refill rate %d, got %d", refillRate, tb.refillRate)
	}

	if tb.lastRefill.IsZero() {
		t.Error("Expected lastRefill to be set")
	}
}

// TestTokenBucket_Allow_ConsumesTokens verifies tokens are consumed
func TestTokenBucket_Allow_ConsumesTokens(t *testing.T) {
	tb := NewTokenBucket(10, 10)

	// Allow 10 requests - all should pass
	for i := 0; i < 10; i++ {
		if !tb.Allow() {
			t.Errorf("Request %d should be allowed", i+1)
		}
	}

	// 11th request should be denied
	if tb.Allow() {
		t.Error("Request 11 should be denied")
	}
}

// TestTokenBucket_Allow_RefillsTokens verifies token refill over time
func TestTokenBucket_Allow_RefillsTokens(t *testing.T) {
	tb := NewTokenBucket(10, 10) // 10 tokens, refill at 10/sec

	// Consume all tokens
	for i := 0; i < 10; i++ {
		tb.Allow()
	}

	// Immediate request should be denied
	if tb.Allow() {
		t.Error("Request should be denied immediately after exhaustion")
	}

	// Wait for 1 second (10 tokens should refill)
	time.Sleep(1 * time.Second)

	// Should be able to make 10 more requests
	for i := 0; i < 10; i++ {
		if !tb.Allow() {
			t.Errorf("Request after refill %d should be allowed", i+1)
		}
	}
}

// TestTokenBucket_Allow_PartialRefill verifies partial token refill
func TestTokenBucket_Allow_PartialRefill(t *testing.T) {
	tb := NewTokenBucket(100, 10) // 100 tokens, refill at 10/sec

	// Consume all tokens
	for i := 0; i < 100; i++ {
		tb.Allow()
	}

	// Wait for 500ms - should get 5 tokens
	time.Sleep(500 * time.Millisecond)

	// Should be able to make exactly 5 requests
	for i := 0; i < 5; i++ {
		if !tb.Allow() {
			t.Errorf("Partial refill request %d should be allowed", i+1)
		}
	}

	// 6th request should be denied
	if tb.Allow() {
		t.Error("Request after partial refill exhaustion should be denied")
	}
}

// TestTokenBucket_Allow_NeverExceedsCapacity verifies tokens never exceed capacity
func TestTokenBucket_Allow_NeverExceedsCapacity(t *testing.T) {
	tb := NewTokenBucket(10, 10)

	// Wait long enough to refill
	time.Sleep(2 * time.Second)

	tb.mu.Lock()
	tokens := tb.tokens
	tb.mu.Unlock()

	if tokens > tb.capacity {
		t.Errorf("Tokens %d exceeded capacity %d", tokens, tb.capacity)
	}
}

// TestTokenBucket_Allow_ConcurrentAccess verifies thread safety
func TestTokenBucket_Allow_ConcurrentAccess(t *testing.T) {
	tb := NewTokenBucket(1000, 1000)

	const numGoroutines = 100
	const requestsPerGoroutine = 10

	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	allowedCount := int64(0)
	var countMu sync.Mutex

	for i := 0; i < numGoroutines; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < requestsPerGoroutine; j++ {
				if tb.Allow() {
					countMu.Lock()
					allowedCount++
					countMu.Unlock()
				}
			}
		}()
	}

	wg.Wait()

	// Should have allowed exactly 1000 requests
	if allowedCount != 1000 {
		t.Errorf("Expected 1000 allowed requests, got %d", allowedCount)
	}
}

// TestTokenBucket_Allow_RateLimitPrecision verifies rate limit precision
func TestTokenBucket_Allow_RateLimitPrecision(t *testing.T) {
	tb := NewTokenBucket(10, 10) // 10 tokens, 10/sec refill

	// Consume all tokens
	for i := 0; i < 10; i++ {
		tb.Allow()
	}

	// Track refill timing
	start := time.Now()
	allowed := false
	for i := 0; i < 10; i++ {
		allowed = tb.Allow()
		if allowed {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	elapsed := time.Since(start)

	if !allowed {
		t.Error("Should have been allowed after refill")
	}

	// Should be approximately 1 second (within 200ms tolerance)
	if elapsed < 800*time.Millisecond || elapsed > 1200*time.Millisecond {
		t.Errorf("Refill took %v, expected ~1s", elapsed)
	}
}

// TestTokenBucket_Allow_BurstCapacity verifies burst capacity
func TestTokenBucket_Allow_BurstCapacity(t *testing.T) {
	tb := NewTokenBucket(100, 10) // 100 tokens, 10/sec refill

	// Should be able to handle burst of 100 requests
	for i := 0; i < 100; i++ {
		if !tb.Allow() {
			t.Errorf("Burst request %d should be allowed", i+1)
		}
	}

	// 101st should be denied
	if tb.Allow() {
		t.Error("Request beyond burst capacity should be denied")
	}
}

// TestTokenBucket_Allow_ZeroRefillRate handles zero refill rate
func TestTokenBucket_Allow_ZeroRefillRate(t *testing.T) {
	tb := NewTokenBucket(10, 0)

	// Consume all tokens
	for i := 0; i < 10; i++ {
		tb.Allow()
	}

	// Wait and try again - should still be denied
	time.Sleep(1 * time.Second)
	if tb.Allow() {
		t.Error("Should be denied with zero refill rate")
	}
}

// TestTokenBucket_Allow_VeryHighRefillRate handles very high refill rate
func TestTokenBucket_Allow_VeryHighRefillRate(t *testing.T) {
	tb := NewTokenBucket(10, 1000000) // 10 tokens, 1M/sec refill

	// Consume all tokens
	for i := 0; i < 10; i++ {
		tb.Allow()
	}

	// Wait 10ms - should get ~10,000 tokens
	time.Sleep(10 * time.Millisecond)

	// Should be able to make 10 requests immediately
	for i := 0; i < 10; i++ {
		if !tb.Allow() {
			t.Errorf("High rate request %d should be allowed", i+1)
		}
	}
}

// BenchmarkTokenBucket_Allow benchmarks the Allow operation
func BenchmarkTokenBucket_Allow(b *testing.B) {
	tb := NewTokenBucket(1000000, 1000000)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tb.Allow()
	}
}

// BenchmarkTokenBucket_Allow_Parallel benchmarks concurrent Allow operations
func BenchmarkTokenBucket_Allow_Parallel(b *testing.B) {
	tb := NewTokenBucket(1000000, 1000000)

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			tb.Allow()
		}
	})
}
