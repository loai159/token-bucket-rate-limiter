package limiter

import (
	"fmt"
	"math"
	"sync"
	"time"
)

type DecisionResult struct {
	Allowed         bool    `json:"allowed"`
	RemainingTokens float64 `json:"remaining_tokens"`
	WaitTimeSeconds float64 `json:"wait_time_seconds"`
	Capacity        float64 `json:"capacity"`
}

type BucketMetrics struct {
	Key                 string  `json:"key"`
	CurrentTokens       float64 `json:"current_tokens"`
	Capacity            float64 `json:"capacity"`
	RefillRate          float64 `json:"refill_rate"`
	TotalRequests       uint64  `json:"total_requests"`
	AllowedRequests     uint64  `json:"allowed_requests"`
	RejectedRequests    uint64  `json:"rejected_requests"`
	TotalTokensConsumed float64 `json:"total_tokens_consumed"`
}

type TokenBucket struct {
	mu                  sync.Mutex
	capacity            float64
	refillRate          float64
	tokens              float64
	lastRefill          time.Time
	totalRequests       uint64
	allowedRequests     uint64
	rejectedRequests    uint64
	totalTokensConsumed float64
}

func NewTokenBucket(capacity, refillRate float64, initialTokens *float64) (*TokenBucket, error) {
	if capacity <= 0 || math.IsNaN(capacity) || math.IsInf(capacity, 0) {
		return nil, fmt.Errorf("%w: capacity must be > 0", ErrInvalidConfig)
	}
	if refillRate <= 0 || math.IsNaN(refillRate) || math.IsInf(refillRate, 0) {
		return nil, fmt.Errorf("%w: refill rate must be > 0", ErrInvalidConfig)
	}

	startTokens := capacity
	if initialTokens != nil {
		if *initialTokens < 0 || *initialTokens > capacity || math.IsNaN(*initialTokens) {
			return nil, fmt.Errorf("%w: initial tokens must be between 0 and capacity", ErrInvalidConfig)
		}
		startTokens = *initialTokens
	}

	return &TokenBucket{
		capacity:   capacity,
		refillRate: refillRate,
		tokens:     startTokens,
		lastRefill: time.Now(),
	}, nil
}

func (tb *TokenBucket) refillLocked(now time.Time) {
	elapsed := now.Sub(tb.lastRefill).Seconds()
	if elapsed > 0 {
		added := elapsed * tb.refillRate
		tb.tokens = math.Min(tb.capacity, tb.tokens+added)
		tb.lastRefill = now
	}
}

func (tb *TokenBucket) Consume(tokens float64) (DecisionResult, error) {
	if tokens <= 0 || math.IsNaN(tokens) || math.IsInf(tokens, 0) {
		return DecisionResult{}, ErrInvalidRequest
	}

	tb.mu.Lock()
	defer tb.mu.Unlock()

	now := time.Now()
	tb.refillLocked(now)
	tb.totalRequests++

	if tb.tokens >= tokens {
		tb.tokens -= tokens
		tb.allowedRequests++
		tb.totalTokensConsumed += tokens
		return DecisionResult{
			Allowed:         true,
			RemainingTokens: tb.tokens,
			WaitTimeSeconds: 0,
			Capacity:        tb.capacity,
		}, nil
	}

	tb.rejectedRequests++
	deficit := tokens - tb.tokens
	waitSeconds := deficit / tb.refillRate

	return DecisionResult{
		Allowed:         false,
		RemainingTokens: tb.tokens,
		WaitTimeSeconds: waitSeconds,
		Capacity:        tb.capacity,
	}, nil
}

func (tb *TokenBucket) Reset() {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.tokens = tb.capacity
	tb.lastRefill = time.Now()
}

func (tb *TokenBucket) Metrics(key string) BucketMetrics {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.refillLocked(time.Now())
	return BucketMetrics{
		Key:                 key,
		CurrentTokens:       tb.tokens,
		Capacity:            tb.capacity,
		RefillRate:          tb.refillRate,
		TotalRequests:       tb.totalRequests,
		AllowedRequests:     tb.allowedRequests,
		RejectedRequests:    tb.rejectedRequests,
		TotalTokensConsumed: tb.totalTokensConsumed,
	}
}

type RateLimiterManager struct {
	mu                sync.RWMutex
	buckets           map[string]*TokenBucket
	defaultCapacity   float64
	defaultRefillRate float64
}

func NewRateLimiterManager(defaultCapacity, defaultRefillRate float64) (*RateLimiterManager, error) {
	if defaultCapacity <= 0 || defaultRefillRate <= 0 {
		return nil, fmt.Errorf("%w: defaults must be > 0", ErrInvalidConfig)
	}
	return &RateLimiterManager{
		buckets:           make(map[string]*TokenBucket),
		defaultCapacity:   defaultCapacity,
		defaultRefillRate: defaultRefillRate,
	}, nil
}

func (m *RateLimiterManager) CreateBucket(key string, capacity, refillRate float64, overwrite bool) error {
	if key == "" {
		return ErrInvalidKey
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.buckets[key]; exists && !overwrite {
		return fmt.Errorf("%w: %s", ErrBucketExists, key)
	}

	bucket, err := NewTokenBucket(capacity, refillRate, nil)
	if err != nil {
		return err
	}
	m.buckets[key] = bucket
	return nil
}

func (m *RateLimiterManager) AllowRequest(key string, tokens float64) (DecisionResult, error) {
	if key == "" {
		return DecisionResult{}, ErrInvalidKey
	}

	m.mu.RLock()
	bucket, exists := m.buckets[key]
	m.mu.RUnlock()

	if !exists {
		m.mu.Lock()
		bucket, exists = m.buckets[key]
		if !exists {
			var err error
			bucket, err = NewTokenBucket(m.defaultCapacity, m.defaultRefillRate, nil)
			if err != nil {
				m.mu.Unlock()
				return DecisionResult{}, err
			}
			m.buckets[key] = bucket
		}
		m.mu.Unlock()
	}

	return bucket.Consume(tokens)
}

func (m *RateLimiterManager) ResetBucket(key string) error {
	m.mu.RLock()
	bucket, exists := m.buckets[key]
	m.mu.RUnlock()

	if !exists {
		return fmt.Errorf("%w: %s", ErrBucketNotFound, key)
	}
	bucket.Reset()
	return nil
}

func (m *RateLimiterManager) RemoveBucket(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.buckets[key]; !exists {
		return fmt.Errorf("%w: %s", ErrBucketNotFound, key)
	}
	delete(m.buckets, key)
	return nil
}

func (m *RateLimiterManager) GetAllMetrics() []BucketMetrics {
	m.mu.RLock()
	keys := make([]string, 0, len(m.buckets))
	buckets := make([]*TokenBucket, 0, len(m.buckets))
	for k, b := range m.buckets {
		keys = append(keys, k)
		buckets = append(buckets, b)
	}
	m.mu.RUnlock()

	results := make([]BucketMetrics, len(keys))
	for i := range keys {
		results[i] = buckets[i].Metrics(keys[i])
	}
	return results
}
