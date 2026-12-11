package limiter

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTokenBucketNormalAndBurstAdmission(t *testing.T) {
	mgr, err := NewRateLimiterManager(5.0, 2.0)
	if err != nil {
		t.Fatalf("unexpected manager init error: %v", err)
	}

	if err := mgr.CreateBucket("client_alpha", 5.0, 2.0, true); err != nil {
		t.Fatalf("failed to create bucket: %v", err)
	}

	for i := 0; i < 5; i++ {
		res, err := mgr.AllowRequest("client_alpha", 1.0)
		if err != nil {
			t.Fatalf("unexpected error on request %d: %v", i, err)
		}
		if !res.Allowed {
			t.Fatalf("expected request %d to be allowed", i)
		}
	}

	rejected, err := mgr.AllowRequest("client_alpha", 1.0)
	if err != nil {
		t.Fatalf("unexpected error on rate-limited check: %v", err)
	}
	if rejected.Allowed {
		t.Fatalf("expected 6th request to be rejected due to empty bucket")
	}
	if rejected.WaitTimeSeconds <= 0 {
		t.Fatalf("expected positive wait time, got %f", rejected.WaitTimeSeconds)
	}
}

func TestTokenBucketRefillAndCapEnforcement(t *testing.T) {
	mgr, err := NewRateLimiterManager(4.0, 10.0)
	if err != nil {
		t.Fatalf("init error: %v", err)
	}

	_, err = mgr.AllowRequest("refill_client", 4.0)
	if err != nil {
		t.Fatalf("initial drain failed: %v", err)
	}

	time.Sleep(250 * time.Millisecond)

	res, err := mgr.AllowRequest("refill_client", 2.0)
	if err != nil {
		t.Fatalf("post-refill request error: %v", err)
	}
	if !res.Allowed {
		t.Fatalf("expected tokens to refill after 250ms")
	}

	time.Sleep(600 * time.Millisecond)

	metricsList := mgr.GetAllMetrics()
	var found bool
	var curTokens float64
	for _, m := range metricsList {
		if m.Key == "refill_client" {
			found = true
			curTokens = m.CurrentTokens
			break
		}
	}
	if !found {
		t.Fatalf("refill_client metrics not found")
	}
	if curTokens > 4.0001 {
		t.Fatalf("tokens exceeded max capacity: got %f, max 4.0", curTokens)
	}
}

func TestEdgeCasesAndInvalidInputs(t *testing.T) {
	_, err := NewRateLimiterManager(0, 2.0)
	if err == nil {
		t.Fatalf("expected error for zero default capacity, got nil")
	}
	_, err = NewRateLimiterManager(-5.0, 2.0)
	if err == nil {
		t.Fatalf("expected error for negative default capacity, got nil")
	}
	_, err = NewRateLimiterManager(10.0, 0)
	if err == nil {
		t.Fatalf("expected error for zero default rate, got nil")
	}
	_, err = NewRateLimiterManager(10.0, -3.0)
	if err == nil {
		t.Fatalf("expected error for negative default rate, got nil")
	}

	mgr, err := NewRateLimiterManager(10.0, 2.0)
	if err != nil {
		t.Fatalf("init error: %v", err)
	}

	if err := mgr.CreateBucket("", 10.0, 2.0, true); err == nil {
		t.Fatalf("expected error for empty key, got nil")
	}

	if err := mgr.CreateBucket("bad_cap", 0, 2.0, true); err == nil {
		t.Fatalf("expected error for zero capacity, got nil")
	}
	if err := mgr.CreateBucket("neg_cap", -5.0, 2.0, true); err == nil {
		t.Fatalf("expected error for negative capacity, got nil")
	}
	if err := mgr.CreateBucket("bad_rate", 10.0, 0, true); err == nil {
		t.Fatalf("expected error for zero rate, got nil")
	}
	if err := mgr.CreateBucket("neg_rate", 10.0, -1.5, true); err == nil {
		t.Fatalf("expected error for negative rate, got nil")
	}

	if err := mgr.CreateBucket("unique_user", 10.0, 2.0, false); err != nil {
		t.Fatalf("unexpected error creating unique_user: %v", err)
	}
	if err := mgr.CreateBucket("unique_user", 20.0, 5.0, false); err == nil {
		t.Fatalf("expected error when overwrite=false for existing bucket, got nil")
	}

	if _, err := mgr.AllowRequest("", 1.0); err == nil {
		t.Fatalf("expected error on AllowRequest with empty key, got nil")
	}
	if _, err := mgr.AllowRequest("unique_user", 0); err == nil {
		t.Fatalf("expected error for zero cost, got nil")
	}
	if _, err := mgr.AllowRequest("unique_user", -2.0); err == nil {
		t.Fatalf("expected error for negative cost, got nil")
	}
	if res, err := mgr.AllowRequest("unique_user", 15.0); err != nil || res.Allowed {
		t.Fatalf("expected request to be rejected when cost exceeds capacity, got allowed=%v, err=%v", res.Allowed, err)
	}

	if err := mgr.ResetBucket("ghost_user"); err == nil {
		t.Fatalf("expected error on reset of missing bucket, got nil")
	}
	if err := mgr.RemoveBucket("ghost_user"); err == nil {
		t.Fatalf("expected error on delete of missing bucket, got nil")
	}
}

func TestConcurrentAccessSafety(t *testing.T) {
	mgr, err := NewRateLimiterManager(50.0, 0.1)
	if err != nil {
		t.Fatalf("init error: %v", err)
	}
	if err := mgr.CreateBucket("shared_endpoint", 50.0, 0.1, true); err != nil {
		t.Fatalf("create error: %v", err)
	}

	const goroutines = 20
	const attemptsPerWorker = 10
	var wg sync.WaitGroup
	var allowedCount atomic.Int64

	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for a := 0; a < attemptsPerWorker; a++ {
				res, err := mgr.AllowRequest("shared_endpoint", 1.0)
				if err == nil && res.Allowed {
					allowedCount.Add(1)
				}
			}
		}()
	}
	wg.Wait()

	if allowedCount.Load() > 51 {
		t.Fatalf("race condition detected: allowed %d requests on capacity 50", allowedCount.Load())
	}
}

func TestPersistenceAndDowntimeRecovery(t *testing.T) {
	tmpDir := t.TempDir()
	snapshotPath := filepath.Join(tmpDir, "state.json")

	mgr, err := NewRateLimiterManager(10.0, 5.0)
	if err != nil {
		t.Fatalf("init error: %v", err)
	}
	if err := mgr.CreateBucket("persist_key", 10.0, 5.0, true); err != nil {
		t.Fatalf("create error: %v", err)
	}
	if _, err := mgr.AllowRequest("persist_key", 8.0); err != nil {
		t.Fatalf("consume error: %v", err)
	}

	if err := mgr.SaveToFile(snapshotPath); err != nil {
		t.Fatalf("save error: %v", err)
	}

	time.Sleep(400 * time.Millisecond)

	restored, err := LoadFromFile(snapshotPath)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}

	metricsList := restored.GetAllMetrics()
	var found bool
	var curTokens float64
	for _, m := range metricsList {
		if m.Key == "persist_key" {
			found = true
			curTokens = m.CurrentTokens
			break
		}
	}
	if !found {
		t.Fatalf("persist_key metrics not found after restore")
	}
	if curTokens < 3.5 {
		t.Fatalf("expected downtime refill recovery (~4.0 tokens), got %f", curTokens)
	}

	corruptPath := filepath.Join(tmpDir, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{invalid-json"), 0644); err != nil {
		t.Fatalf("failed writing corrupt test file: %v", err)
	}
	if _, err := LoadFromFile(corruptPath); err == nil {
		t.Fatalf("expected error loading corrupted JSON snapshot")
	}
}
