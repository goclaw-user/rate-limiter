package unit

import (
	"sync"
	"testing"
	"time"
)

// FixedWindowCounter implements fixed window rate limiting
type FixedWindowCounter struct {
	maxRequests int64
	window      time.Duration
	count       int64
	windowStart time.Time
	mu          sync.RWMutex
}

// NewFixedWindowCounter creates a new fixed window counter
func NewFixedWindowCounter(maxRequests int64, window time.Duration) *FixedWindowCounter {
	now := time.Now()
	return &FixedWindowCounter{
		maxRequests: maxRequests,
		window:      window,
		count:       0,
		windowStart: now,
	}
}

// Allow checks if a request should be allowed
func (fw *FixedWindowCounter) Allow() bool {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(fw.windowStart)

	// Reset if window has passed
	if elapsed >= fw.window {
		fw.count = 0
		fw.windowStart = now
		elapsed = 0
	}

	// Check if we're within the limit
	if fw.count < fw.maxRequests {
		fw.count++
		return true
	}

	return false
}

// Count returns current count in the window
func (fw *FixedWindowCounter) Count() int64 {
	fw.mu.RLock()
	defer fw.mu.RUnlock()

	now := time.Now()
	elapsed := now.Sub(fw.windowStart)

	// Return 0 if window has passed
	if elapsed >= fw.window {
		return 0
	}

	return fw.count
}

// Reset manually resets the counter
func (fw *FixedWindowCounter) Reset() {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	fw.count = 0
	fw.windowStart = time.Now()
}

// TestNewFixedWindowCounter_InitialState verifies initial state
func TestNewFixedWindowCounter_InitialState(t *testing.T) {
	maxRequests := int64(100)
	window := time.Minute

	fw := NewFixedWindowCounter(maxRequests, window)

	if fw.maxRequests != maxRequests {
		t.Errorf("Expected maxRequests %d, got %d", maxRequests, fw.maxRequests)
	}

	if fw.window != window {
		t.Errorf("Expected window %v, got %v", window, fw.window)
	}

	if fw.count != 0 {
		t.Errorf("Expected count 0, got %d", fw.count)
	}

	if fw.windowStart.IsZero() {
		t.Error("Expected windowStart to be set")
	}
}

// TestFixedWindowCounter_Allow_BasicAllowance verifies basic allowance
func TestFixedWindowCounter_Allow_BasicAllowance(t *testing.T) {
	fw := NewFixedWindowCounter(5, time.Minute)

	for i := 0; i < 5; i++ {
		if !fw.Allow() {
			t.Errorf("Request %d should be allowed", i+1)
		}
	}

	// 6th request should be denied
	if fw.Allow() {
		t.Error("Request 6 should be denied")
	}
}

// TestFixedWindowCounter_Allow_WindowReset verifies window reset
func TestFixedWindowCounter_Allow_WindowReset(t *testing.T) {
	fw := NewFixedWindowCounter(5, 500*time.Millisecond)

	// Make 5 requests
	for i := 0; i < 5; i++ {
		if !fw.Allow() {
			t.Errorf("Initial request %d should be allowed", i+1)
		}
	}

	// Should be denied immediately
	if fw.Allow() {
		t.Error("Should be denied after 5 requests")
	}

	// Wait for window to reset
	time.Sleep(600 * time.Millisecond)

	// Should be allowed again
	if !fw.Allow() {
		t.Error("Should be allowed after window reset")
	}
}

// TestFixedWindowCounter_Count_ReturnsCorrectCount verifies count accuracy
func TestFixedWindowCounter_Count_ReturnsCorrectCount(t *testing.T) {
	fw := NewFixedWindowCounter(10, time.Minute)

	// Make 5 requests
	for i := 0; i < 5; i++ {
		fw.Allow()
	}

	if count := fw.Count(); count != 5 {
		t.Errorf("Expected count 5, got %d", count)
	}

	// Wait past window
	time.Sleep(100 * time.Millisecond)

	// Count should still be 5 (no reset yet)
	if count := fw.Count(); count != 5 {
		t.Errorf("Expected count 5 before reset, got %d", count)
	}
}

// TestFixedWindowCounter_Allow_ConcurrentAccess verifies thread safety
func TestFixedWindowCounter_Allow_ConcurrentAccess(t *testing.T) {
	fw := NewFixedWindowCounter(1000, time.Minute)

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
				if fw.Allow() {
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

// TestFixedWindowCounter_Allow_BoundaryTiming verifies boundary timing
func TestFixedWindowCounter_Allow_BoundaryTiming(t *testing.T) {
	fw := NewFixedWindowCounter(10, 1*time.Second)

	// Make 10 requests
	for i := 0; i < 10; i++ {
		if !fw.Allow() {
			t.Errorf("Boundary request %d should be allowed", i+1)
		}
	}

	// Wait for just before window resets
	time.Sleep(900 * time.Millisecond)

	// Should still be denied
	if fw.Allow() {
		t.Error("Should be denied just before window reset")
	}

	// Wait for window to reset
	time.Sleep(200 * time.Millisecond)

	// Should be allowed now
	if !fw.Allow() {
		t.Error("Should be allowed after window reset")
	}
}

// TestFixedWindowCounter_Allow_BurstAtWindowStart verifies burst at window start
func TestFixedWindowCounter_Allow_BurstAtWindowStart(t *testing.T) {
	fw := NewFixedWindowCounter(100, time.Second)

	// Should handle burst of 100 at window start
	for i := 0; i < 100; i++ {
		if !fw.Allow() {
			t.Errorf("Burst request %d should be allowed", i+1)
		}
	}

	// 101st should be denied
	if fw.Allow() {
		t.Error("Request beyond burst should be denied")
	}
}

// TestFixedWindowCounter_Allow_UniformDistribution verifies uniform distribution
func TestFixedWindowCounter_Allow_UniformDistribution(t *testing.T) {
	fw := NewFixedWindowCounter(60, time.Minute)

	// Spread 60 requests evenly over the window
	interval := time.Minute / 60

	for i := 0; i < 60; i++ {
		if !fw.Allow() {
			t.Errorf("Uniform request %d should be allowed", i+1)
		}
		time.Sleep(interval)
	}

	// 61st should be denied (window hasn't reset yet)
	if fw.Allow() {
		t.Error("Should be denied after uniform distribution limit")
	}
}

// TestFixedWindowCounter_Allow_RapidBurstDenial verifies rapid burst denial
func TestFixedWindowCounter_Allow_RapidBurstDenial(t *testing.T) {
	fw := NewFixedWindowCounter(10, time.Minute)

	// Make 10 requests rapidly
	for i := 0; i < 10; i++ {
		if !fw.Allow() {
			t.Errorf("Rapid request %d should be allowed", i+1)
		}
	}

	// All subsequent rapid requests should be denied
	for i := 0; i < 10; i++ {
		if fw.Allow() {
			t.Errorf("Rapid denial request %d should be denied", i+11)
		}
	}
}

// TestFixedWindowCounter_Allow_WindowGranularity verifies window granularity
func TestFixedWindowCounter_Allow_WindowGranularity(t *testing.T) {
	fw := NewFixedWindowCounter(10, 100*time.Millisecond)

	// Make 10 requests
	for i := 0; i < 10; i++ {
		if !fw.Allow() {
			t.Errorf("Granular request %d should be allowed", i+1)
		}
	}

	// Wait for window to reset
	time.Sleep(110 * time.Millisecond)

	// Should be allowed again
	for i := 0; i < 10; i++ {
		if !fw.Allow() {
			t.Errorf("Post-reset granular request %d should be allowed", i+1)
		}
	}
}

// TestFixedWindowCounter_Allow_EdgeCaseExactWindow verifies exact window boundary
func TestFixedWindowCounter_Allow_EdgeCaseExactWindow(t *testing.T) {
	fw := NewFixedWindowCounter(10, time.Second)

	// Record exact start time
	start := time.Now()

	// Make 10 requests
	for i := 0; i < 10; i++ {
		fw.Allow()
	}

	// Wait exactly 1 second
	elapsed := time.Since(start)
	if elapsed < time.Second {
		time.Sleep(time.Second - elapsed)
	}

	// Should be allowed (window reset)
	if !fw.Allow() {
		t.Error("Should be allowed at exact window boundary")
	}
}

// TestFixedWindowCounter_Reset_ManualReset verifies manual reset
func TestFixedWindowCounter_Reset_ManualReset(t *testing.T) {
	fw := NewFixedWindowCounter(5, time.Minute)

	// Make 5 requests
	for i := 0; i < 5; i++ {
		fw.Allow()
	}

	// Should be denied
	if fw.Allow() {
		t.Error("Should be denied before reset")
	}

	// Manually reset
	fw.Reset()

	// Should be allowed again
	for i := 0; i < 5; i++ {
		if !fw.Allow() {
			t.Errorf("Post-reset request %d should be allowed", i+1)
		}
	}
}

// TestFixedWindowCounter_Allow_ZeroWindow handles zero window edge case
func TestFixedWindowCounter_Allow_ZeroWindow(t *testing.T) {
	fw := NewFixedWindowCounter(10, 0)

	// Should allow all requests (window is 0, so instant reset)
	for i := 0; i < 20; i++ {
		if !fw.Allow() {
			t.Errorf("Zero window request %d should be allowed", i+1)
		}
	}
}

// TestFixedWindowCounter_Allow_ZeroMaxRequests handles zero limit
func TestFixedWindowCounter_Allow_ZeroMaxRequests(t *testing.T) {
	fw := NewFixedWindowCounter(0, time.Minute)

	// Should deny all requests
	for i := 0; i < 5; i++ {
		if fw.Allow() {
			t.Errorf("Zero limit request %d should be denied", i+1)
		}
	}
}

// BenchmarkFixedWindowCounter_Allow benchmarks Allow operation
func BenchmarkFixedWindowCounter_Allow(b *testing.B) {
	fw := NewFixedWindowCounter(1000000, time.Minute)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fw.Allow()
	}
}

// BenchmarkFixedWindowCounter_Allow_WithReset benchmarks with window resets
func BenchmarkFixedWindowCounter_Allow_WithReset(b *testing.B) {
	fw := NewFixedWindowCounter(10000, 100*time.Millisecond)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fw.Allow()
	}
}

// BenchmarkFixedWindowCounter_Allow_Parallel benchmarks concurrent access
func BenchmarkFixedWindowCounter_Allow_Parallel(b *testing.B) {
	fw := NewFixedWindowCounter(1000000, time.Minute)

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			fw.Allow()
		}
	})
}
