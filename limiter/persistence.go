 package limiter

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"
)

type bucketSnapshot struct {
	Capacity            float64 `json:"capacity"`
	RefillRate          float64 `json:"refill_rate"`
	Tokens              float64 `json:"tokens"`
	TotalRequests       uint64  `json:"total_requests"`
	AllowedRequests     uint64  `json:"allowed_requests"`
	RejectedRequests    uint64  `json:"rejected_requests"`
	TotalTokensConsumed float64 `json:"total_tokens_consumed"`
}

type managerSnapshot struct {
	Version           int                       `json:"version"`
	SavedAtUnixNano   int64                     `json:"saved_at_unix_nano"`
	DefaultCapacity   float64                   `json:"default_capacity"`
	DefaultRefillRate float64                   `json:"default_refill_rate"`
	Buckets           map[string]bucketSnapshot `json:"buckets"`
}

func (m *RateLimiterManager) SaveToFile(path string) error {
	now := time.Now()
	metrics := m.GetAllMetrics()

	m.mu.RLock()
	snap := managerSnapshot{
		Version:           1,
		SavedAtUnixNano:   now.UnixNano(),
		DefaultCapacity:   m.defaultCapacity,
		DefaultRefillRate: m.defaultRefillRate,
		Buckets:           make(map[string]bucketSnapshot, len(metrics)),
	}
	m.mu.RUnlock()

	for _, bm := range metrics {
		snap.Buckets[bm.Key] = bucketSnapshot{
			Capacity:            bm.Capacity,
			RefillRate:          bm.RefillRate,
			Tokens:              bm.CurrentTokens,
			TotalRequests:       bm.TotalRequests,
			AllowedRequests:     bm.AllowedRequests,
			RejectedRequests:    bm.RejectedRequests,
			TotalTokensConsumed: bm.TotalTokensConsumed,
		}
	}

	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	tmpFile, err := os.CreateTemp(dir, ".limiter_state_*.tmp")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}
	tmpName := tmpFile.Name()

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		os.Remove(tmpName)
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}
	if err := tmpFile.Sync(); err != nil {
		tmpFile.Close()
		os.Remove(tmpName)
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}
	if err := tmpFile.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	return nil
}

func LoadFromFile(path string) (*RateLimiterManager, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	var snap managerSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPersistence, err)
	}

	mgr, err := NewRateLimiterManager(snap.DefaultCapacity, snap.DefaultRefillRate)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	savedAt := time.Unix(0, snap.SavedAtUnixNano)
	downtimeSeconds := now.Sub(savedAt).Seconds()
	if downtimeSeconds < 0 {
		downtimeSeconds = 0
	}

	for key, bSnap := range snap.Buckets {
		recovered := math.Min(bSnap.Capacity, bSnap.Tokens+(downtimeSeconds*bSnap.RefillRate))
		if recovered < 0 {
			recovered = 0
		}
		tb, err := NewTokenBucket(bSnap.Capacity, bSnap.RefillRate, &recovered)
		if err != nil {
			return nil, err
		}
		tb.totalRequests = bSnap.TotalRequests
		tb.allowedRequests = bSnap.AllowedRequests
		tb.rejectedRequests = bSnap.RejectedRequests
		tb.totalTokensConsumed = bSnap.TotalTokensConsumed
		mgr.buckets[key] = tb
	}

	return mgr, nil
}
