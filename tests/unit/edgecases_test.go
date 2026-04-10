package unit

import (
	"sync"
	"testing"
	"time"
)

// TestRateLimiter_EdgeCase_ConcurrentWindowBoundary tests concurrent access at window boundaries
func TestRateLimiter_EdgeCase_ConcurrentWindowBoundary(t *testing.T) {
	fw := NewFixedWindowCounter(10, 100*time.Millisecond)

	const numGoroutines = 20
	requestsPerGoroutine := 5

	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	successCount := int64(0)
	var countMu sync.Mutex

	for i := 0; i < numGoroutines; i++ {
		go func(delay time.Duration) {
			defer wg.Done()
			time.Sleep(delay)
			for j := 0; j < requestsPerGoroutine; j++ {
				if fw.Allow() {
					countMu.Lock()
					successCount++
					countMu.Unlock()
				}
				time.Sleep(10 * time.Millisecond)
			}
		}(time.Duration(i) * 5 * time.Millisecond)
	}

	wg.Wait()

	// Should allow exactly 10 requests
	if successCount != 10 {
		t.Errorf("Expected 10 successful requests, got %d", successCount)
	}
}

// TestRateLimiter_EdgeCase_RapidFireBurst tests rapid-fire burst requests
func TestRateLimiter_EdgeCase_RapidFireBurst(t *testing.T) {
	tb := NewTokenBucket(1000, 1000)

	// Fire 1000 requests as fast as possible
	successCount := 0
	for i := 0; i < 1000; i++ {
		if tb.Allow() {
			successCount++
		}
	}

	if successCount != 1000 {
		t.Errorf("Expected 1000 successful rapid requests, got %d", successCount)
	}

	// 1001st should fail
	if tb.Allow() {
		t.Error("Request beyond burst should fail")
	}
}

// TestRateLimiter_EdgeCase_ClockDriftHandling tests handling of clock drift
func TestRateLimiter_EdgeCase_ClockDriftHandling(t *testing.T) {
	sw := NewSlidingWindowCounter(10, time.Second)

	// Make requests with simulated clock drift
	for i := 0; i < 5; i++ {
		if !sw.Allow() {
			t.Errorf("Request %d should be allowed", i+1)
		}
		time.Sleep(100 * time.Millisecond)
	}

	// Simulate clock jump forward
	time.Sleep(1100 * time.Millisecond)

	// Window should have expired
	if count := sw.Count(); count != 0 {
		t.Errorf("Expected 0 count after clock drift, got %d", count)
	}

	// Should be able to make 10 requests
	for i := 0; i < 10; i++ {
		if !sw.Allow() {
			t.Errorf("Post-drift request %d should be allowed", i+1)
		}
	}
}

// TestRateLimiter_EdgeCase_ExpiredKeyHandling tests handling of expired keys
func TestRateLimiter_EdgeCase_ExpiredKeyHandling(t *testing.T) {
	sw := NewSlidingWindowCounter(10, 500*time.Millisecond)

	// Make 10 requests
	for i := 0; i < 10; i++ {
		sw.Allow()
	}

	// Wait for window to expire
	time.Sleep(600 * time.Millisecond)

	// All requests should be expired
	if count := sw.Count(); count != 0 {
		t.Errorf("Expected 0 count after expiration, got %d", count)
	}

	// Should be able to make 10 new requests
	for i := 0; i < 10; i++ {
		if !sw.Allow() {
			t.Errorf("Post-expiration request %d should be allowed", i+1)
		}
	}
}

// TestRateLimiter_EdgeCase_NegativeValues tests negative value handling
func TestRateLimiter_EdgeCase_NegativeValues(t *testing.T) {
	// This test documents behavior with edge case inputs
	// In production, validation should prevent these

	// Token bucket with negative refill rate (should behave like zero)
	tb := NewTokenBucket(10, -10)

	for i := 0; i < 10; i++ {
		if !tb.Allow() {
			t.Errorf("Initial request %d should be allowed", i+1)
		}
	}

	// Should be denied (negative rate = no refill)
	if tb.Allow() {
		t.Error("Should be denied with negative refill rate")
	}
}

// TestRateLimiter_EdgeCase_VeryLargeWindow tests very large window handling
func TestRateLimiter_EdgeCase_VeryLargeWindow(t *testing.T) {
	fw := NewFixedWindowCounter(10, 24*time.Hour)

	// Make 10 requests
	for i := 0; i < 10; i++ {
		if !fw.Allow() {
			t.Errorf("Large window request %d should be allowed", i+1)
		}
	}

	// Should be denied
	if fw.Allow() {
		t.Error("Should be denied with large window")
	}

	// Count should be 10
	if count := fw.Count(); count != 10 {
		t.Errorf("Expected count 10, got %d", count)
	}
}

// TestRateLimiter_EdgeCase_VerySmallWindow tests very small window handling
func TestRateLimiter_EdgeCase_VerySmallWindow(t *testing.T) {
	fw := NewFixedWindowCounter(10, time.Nanosecond)

	// Make requests - window resets extremely fast
	successCount := 0
	for i := 0; i < 100; i++ {
		if fw.Allow() {
			successCount++
		}
	}

	// Should allow all requests (window resets between each)
	if successCount != 100 {
		t.Errorf("Expected 100 successful requests with nanosecond window, got %d", successCount)
	}
}

// TestRateLimiter_EdgeCase_MultipleKeys tests handling multiple independent keys
func TestRateLimiter_EdgeCase_MultipleKeys(t *testing.T) {
	counters := make(map[string]*SlidingWindowCounter)
	keys := []string{"user1", "user2", "user3", "user4", "user5"}

	// Create independent counters for each key
	for _, key := range keys {
		counters[key] = NewSlidingWindowCounter(5, time.Second)
	}

	// Each user should get 5 requests
	for _, key := range keys {
		for i := 0; i < 5; i++ {
			if !counters[key].Allow() {
				t.Errorf("User %s request %d should be allowed", key, i+1)
			}
		}
		// 6th should be denied
		if counters[key].Allow() {
			t.Errorf("User %s request 6 should be denied", key)
		}
	}
}

// TestRateLimiter_EdgeCase_RaceConditionWindowReset tests race conditions during window reset
func TestRateLimiter_EdgeCase_RaceConditionWindowReset(t *testing.T) {
	fw := NewFixedWindowCounter(100, 100*time.Millisecond)

	const numGoroutines = 50
	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	successCount := int64(0)
	var countMu sync.Mutex

	// Start goroutines that will hit window boundary
	for i := 0; i < numGoroutines; i++ {
		go func(delay time.Duration) {
			defer wg.Done()
			time.Sleep(delay)
			for j := 0; j < 10; j++ {
				if fw.Allow() {
					countMu.Lock()
					successCount++
					countMu.Unlock()
				}
			}
		}(time.Duration(i) * 2 * time.Millisecond)
	}

	wg.Wait()

	// Should allow exactly 100 requests (some may hit window reset)
	// The exact count depends on timing, but should be >= 100
	if successCount < 100 {
		t.Errorf("Expected at least 100 successful requests, got %d", successCount)
	}
}

// TestRateLimiter_EdgeCase_LowRateLimit tests behavior with very low rate limits
func TestRateLimiter_EdgeCase_LowRateLimit(t *testing.T) {
	tb := NewTokenBucket(1, 1) // 1 token, 1/sec refill

	// First request should succeed
	if !tb.Allow() {
		t.Error("First request should be allowed")
	}

	// Should be denied for ~1 second
	start := time.Now()
	allowed := false
	for !allowed && time.Since(start) < 2*time.Second {
		allowed = tb.Allow()
		time.Sleep(50 * time.Millisecond)
	}

	if !allowed {
		t.Error("Should be allowed after 1 second")
	}
}

// TestRateLimiter_EdgeCase_HighRateLimit tests behavior with very high rate limits
func TestRateLimiter_EdgeCase_HighRateLimit(t *testing.T) {
	tb := NewTokenBucket(1000000, 1000000)

	// Should handle 1M requests rapidly
	successCount := 0
	for i := 0; i < 1000000; i++ {
		if tb.Allow() {
			successCount++
		}
	}

	if successCount != 1000000 {
		t.Errorf("Expected 1M successful requests, got %d", successCount)
	}
}

// TestRateLimiter_EdgeCase_MemoryLeak checks for memory leaks with long-running counters
func TestRateLimiter_EdgeCase_MemoryLeak(t *testing.T) {
	sw := NewSlidingWindowCounter(1000, time.Second)

	// Run for 10 seconds with 10 requests per second
	for i := 0; i < 10; i++ {
		for j := 0; j < 10; j++ {
			sw.Allow()
		}
		time.Sleep(1 * time.Second)
	}

	// Slice should not grow unbounded - count should be at most 100
	sw.mu.Lock()
	sliceLen := len(sw.requests)
	sw.mu.Unlock()

	if sliceLen > 100 {
		t.Errorf("Slice length %d indicates potential memory leak", sliceLen)
	}
}

// TestRateLimiter_EdgeCase_OverflowProtection tests protection against overflow
func TestRateLimiter_EdgeCase_OverflowProtection(t *testing.T) {
	tb := NewTokenBucket(int64(^uint64(0)>>1), int64(^uint64(0)>>1))

	// Should handle max int64 values without overflow
	if !tb.Allow() {
		t.Error("First request should be allowed with max capacity")
	}

	tb.mu.Lock()
	tokens := tb.tokens
	tb.mu.Unlock()

	// Should be max - 1 after one consumption
	if tokens != int64(^uint64(0)>>1)-1 {
		t.Errorf("Expected max-1 tokens, got %d", tokens)
	}
}

// TestRateLimiter_EdgeCase_ImmediateWindowReset tests immediate window reset scenarios
func TestRateLimiter_EdgeCase_ImmediateWindowReset(t *testing.T) {
	fw := NewFixedWindowCounter(10, 50*time.Millisecond)

	// Make 10 requests
	for i := 0; i < 10; i++ {
		if !fw.Allow() {
			t.Errorf("Request %d should be allowed", i+1)
		}
	}

	// Wait for window reset
	time.Sleep(60 * time.Millisecond)

	// Should be able to make 10 more requests immediately
	for i := 0; i < 10; i++ {
		if !fw.Allow() {
			t.Errorf("Post-reset request %d should be allowed", i+1)
		}
	}
}

// BenchmarkEdgeCase_ConcurrentWindowAccess benchmarks concurrent boundary access
func BenchmarkEdgeCase_ConcurrentWindowAccess(b *testing.B) {
	fw := NewFixedWindowCounter(10000, 100*time.Millisecond)

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			fw.Allow()
		}
	})
}

// BenchmarkEdgeCase_RapidFireBurst benchmarks rapid burst handling
func BenchmarkEdgeCase_RapidFireBurst(b *testing.B) {
	tb := NewTokenBucket(100000, 100000)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tb.Allow()
	}
}
