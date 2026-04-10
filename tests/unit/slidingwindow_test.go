package unit

import (
	"sync"
	"testing"
	"time"
)

// SlidingWindowCounter implements sliding window rate limiting
type SlidingWindowCounter struct {
	maxRequests int64
	window      time.Duration
	requests    []time.Time
	mu          sync.Mutex
}

// NewSlidingWindowCounter creates a new sliding window counter
func NewSlidingWindowCounter(maxRequests int64, window time.Duration) *SlidingWindowCounter {
	return &SlidingWindowCounter{
		maxRequests: maxRequests,
		window:      window,
		requests:    make([]time.Time, 0),
	}
}

// Allow checks if a request should be allowed
func (sw *SlidingWindowCounter) Allow() bool {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-sw.window)

	// Remove requests outside the window
	valid := 0
	for _, req := range sw.requests {
		if req.After(cutoff) {
			sw.requests[valid] = req
			valid++
		}
	}
	sw.requests = sw.requests[:valid]

	// Check if we're within the limit
	if int64(len(sw.requests)) < sw.maxRequests {
		sw.requests = append(sw.requests, now)
		return true
	}

	return false
}

// Count returns current request count in the window
func (sw *SlidingWindowCounter) Count() int {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-sw.window)

	count := 0
	for _, req := range sw.requests {
		if req.After(cutoff) {
			count++
		}
	}

	return count
}

// TestNewSlidingWindowCounter_InitialState verifies initial state
func TestNewSlidingWindowCounter_InitialState(t *testing.T) {
	maxRequests := int64(100)
	window := time.Minute

	sw := NewSlidingWindowCounter(maxRequests, window)

	if sw.maxRequests != maxRequests {
		t.Errorf("Expected maxRequests %d, got %d", maxRequests, sw.maxRequests)
	}

	if sw.window != window {
		t.Errorf("Expected window %v, got %v", window, sw.window)
	}

	if sw.requests == nil {
		t.Error("Expected requests slice to be initialized")
	}

	if len(sw.requests) != 0 {
		t.Errorf("Expected empty requests slice, got %d items", len(sw.requests))
	}
}

// TestSlidingWindowCounter_Allow_BasicAllowance verifies basic allowance
func TestSlidingWindowCounter_Allow_BasicAllowance(t *testing.T) {
	sw := NewSlidingWindowCounter(5, time.Minute)

	for i := 0; i < 5; i++ {
		if !sw.Allow() {
			t.Errorf("Request %d should be allowed", i+1)
		}
	}

	// 6th request should be denied
	if sw.Allow() {
		t.Error("Request 6 should be denied")
	}
}

// TestSlidingWindowCounter_Allow_SlidingExpiration verifies sliding expiration
func TestSlidingWindowCounter_Allow_SlidingExpiration(t *testing.T) {
	sw := NewSlidingWindowCounter(5, 500*time.Millisecond)

	// Make 5 requests
	for i := 0; i < 5; i++ {
		if !sw.Allow() {
			t.Errorf("Initial request %d should be allowed", i+1)
		}
		time.Sleep(100 * time.Millisecond)
	}

	// Should be denied immediately
	if sw.Allow() {
		t.Error("Should be denied after 5 requests")
	}

	// Wait for window to slide
	time.Sleep(600 * time.Millisecond)

	// Should be allowed again
	if !sw.Allow() {
		t.Error("Should be allowed after window slides")
	}
}

// TestSlidingWindowCounter_Count_ReturnsCorrectCount verifies count accuracy
func TestSlidingWindowCounter_Count_ReturnsCorrectCount(t *testing.T) {
	sw := NewSlidingWindowCounter(10, time.Minute)

	// Make 5 requests
	for i := 0; i < 5; i++ {
		sw.Allow()
	}

	if count := sw.Count(); count != 5 {
		t.Errorf("Expected count 5, got %d", count)
	}

	// Wait past window
	time.Sleep(100 * time.Millisecond)

	// Count should still be 5 (no requests expired yet)
	if count := sw.Count(); count != 5 {
		t.Errorf("Expected count 5 before expiration, got %d", count)
	}
}

// TestSlidingWindowCounter_Allow_ConcurrentAccess verifies thread safety
func TestSlidingWindowCounter_Allow_ConcurrentAccess(t *testing.T) {
	sw := NewSlidingWindowCounter(1000, time.Minute)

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
				if sw.Allow() {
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

// TestSlidingWindowCounter_Allow_WindowBoundaryHandling verifies boundary handling
func TestSlidingWindowCounter_Allow_WindowBoundaryHandling(t *testing.T) {
	sw := NewSlidingWindowCounter(10, 1*time.Second)

	// Make requests at exact boundaries
	start := time.Now()

	// First 10 requests
	for i := 0; i < 10; i++ {
		if !sw.Allow() {
			t.Errorf("Boundary request %d should be allowed", i+1)
		}
	}

	// Wait for just before window expires
	time.Sleep(900 * time.Millisecond)

	// Should still be denied
	if sw.Allow() {
		t.Error("Should be denied just before window expires")
	}

	// Wait for window to fully expire
	time.Sleep(200 * time.Millisecond)

	// Should be allowed now
	if !sw.Allow() {
		t.Error("Should be allowed after window expires")
	}
}

// TestSlidingWindowCounter_Allow_RapidRequests verifies rapid request handling
func TestSlidingWindowCounter_Allow_RapidRequests(t *testing.T) {
	sw := NewSlidingWindowCounter(100, time.Second)

	// Make 100 rapid requests
	for i := 0; i < 100; i++ {
		if !sw.Allow() {
			t.Errorf("Rapid request %d should be allowed", i+1)
		}
	}

	// 101st should be denied
	if sw.Allow() {
		t.Error("Request beyond limit should be denied")
	}
}

// TestSlidingWindowCounter_Allow_LongDistributedRequests verifies distributed requests
func TestSlidingWindowCounter_Allow_LongDistributedRequests(t *testing.T) {
	sw := NewSlidingWindowCounter(60, time.Minute)

	// Spread requests over time
	for i := 0; i < 60; i++ {
		if !sw.Allow() {
			t.Errorf("Distributed request %d should be allowed", i+1)
		}
		time.Sleep(500 * time.Millisecond)
	}

	// Should always be allowed with this distribution
	if !sw.Allow() {
		t.Error("Should be allowed with distributed requests")
	}
}

// TestSlidingWindowCounter_Allow_WindowEviction verifies old request eviction
func TestSlidingWindowCounter_Allow_WindowEviction(t *testing.T) {
	sw := NewSlidingWindowCounter(10, 500*time.Millisecond)

	// Make 10 requests
	for i := 0; i < 10; i++ {
		sw.Allow()
	}

	// Wait for window to pass
	time.Sleep(600 * time.Millisecond)

	// Old requests should be evicted
	if count := sw.Count(); count != 0 {
		t.Errorf("Expected 0 count after eviction, got %d", count)
	}

	// Should be able to make 10 more requests
	for i := 0; i < 10; i++ {
		if !sw.Allow() {
			t.Errorf("Post-eviction request %d should be allowed", i+1)
		}
	}
}

// TestSlidingWindowCounter_Allow_PartialEviction verifies partial eviction
func TestSlidingWindowCounter_Allow_PartialEviction(t *testing.T) {
	sw := NewSlidingWindowCounter(20, 1*time.Second)

	// Make 20 requests spread over time
	for i := 0; i < 20; i++ {
		sw.Allow()
		time.Sleep(50 * time.Millisecond)
	}

	// Wait for 600ms - half the requests should be evicted
	time.Sleep(600 * time.Millisecond)

	// Should have room for 10 more requests
	for i := 0; i < 10; i++ {
		if !sw.Allow() {
			t.Errorf("Partial eviction request %d should be allowed", i+1)
		}
	}

	// 11th should be denied
	if sw.Allow() {
		t.Error("Should be denied after partial eviction limit")
	}
}

// TestSlidingWindowCounter_Allow_ZeroWindow handles zero window edge case
func TestSlidingWindowCounter_Allow_ZeroWindow(t *testing.T) {
	sw := NewSlidingWindowCounter(10, 0)

	// Should allow all requests (window is 0, so nothing expires)
	for i := 0; i < 20; i++ {
		if !sw.Allow() {
			t.Errorf("Zero window request %d should be allowed", i+1)
		}
	}
}

// TestSlidingWindowCounter_Allow_ZeroMaxRequests handles zero limit
func TestSlidingWindowCounter_Allow_ZeroMaxRequests(t *testing.T) {
	sw := NewSlidingWindowCounter(0, time.Minute)

	// Should deny all requests
	for i := 0; i < 5; i++ {
		if sw.Allow() {
			t.Errorf("Zero limit request %d should be denied", i+1)
		}
	}
}

// BenchmarkSlidingWindowCounter_Allow benchmarks Allow operation
func BenchmarkSlidingWindowCounter_Allow(b *testing.B) {
	sw := NewSlidingWindowCounter(1000000, time.Minute)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sw.Allow()
	}
}

// BenchmarkSlidingWindowCounter_Allow_WithEviction benchmarks with eviction
func BenchmarkSlidingWindowCounter_Allow_WithEviction(b *testing.B) {
	sw := NewSlidingWindowCounter(10000, 100*time.Millisecond)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sw.Allow()
	}
}

// BenchmarkSlidingWindowCounter_Allow_Parallel benchmarks concurrent access
func BenchmarkSlidingWindowCounter_Allow_Parallel(b *testing.B) {
	sw := NewSlidingWindowCounter(1000000, time.Minute)

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			sw.Allow()
		}
	})
}
