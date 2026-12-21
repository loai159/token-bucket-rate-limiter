package ui

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"

	"token-bucket-go/limiter"
)

const (
	burstSize       = 5
	stressWorkers   = 32
	stressPerWorker = 32
)

var stressKeys = []string{"stress_edge_1", "stress_edge_2", "stress_edge_3", "stress_edge_4"}

func (s *UIState) handleCreate() {
	key := s.currentKey()
	capVal, err1 := strconv.ParseFloat(strings.TrimSpace(s.capEditor.Text()), 64)
	rateVal, err2 := strconv.ParseFloat(strings.TrimSpace(s.rateEditor.Text()), 64)

	if key == "" || err1 != nil || err2 != nil {
		s.setStatus("Invalid bucket parameters", colDanger)
		s.addLog("ERROR: Enter valid Key, Capacity (>0), and Refill Rate (>0).")
		return
	}

	if err := s.getManager().CreateBucket(key, capVal, rateVal, true); err != nil {
		s.setStatus("Create failed: "+err.Error(), colDanger)
		s.addLog("ERROR: " + err.Error())
		return
	}

	s.setStatus(fmt.Sprintf("Bucket '%s' configured", key), colSuccess)
	s.addLog(fmt.Sprintf("CREATED/UPDATED | key='%s' | cap=%.1f | rate=%.1f/s", key, capVal, rateVal))
}

func (s *UIState) handleSend(count int) {
	key := s.currentKey()
	cost, err := strconv.ParseFloat(strings.TrimSpace(s.costEditor.Text()), 64)
	if key == "" || err != nil || cost <= 0 {
		s.setStatus("Invalid request parameters", colDanger)
		s.addLog("ERROR: Provide valid Key and positive Token Cost.")
		return
	}

	mgr := s.getManager()
	for i := 0; i < count; i++ {
		res, err := mgr.AllowRequest(key, cost)
		if err != nil {
			s.setStatus("Request failed: "+err.Error(), colDanger)
			s.addLog("ERROR: " + err.Error())
			break
		}
		if res.Allowed {
			s.setStatus(fmt.Sprintf("ALLOWED (%s) — %.2f tokens left", key, res.RemainingTokens), colSuccess)
			s.addLog(fmt.Sprintf("ALLOWED  | key='%s' | cost=%.1f | remaining=%.2f", key, cost, res.RemainingTokens))
		} else {
			s.setStatus(fmt.Sprintf("RATE LIMITED (%s) — retry in %.2fs", key, res.WaitTimeSeconds), colWarning)
			s.addLog(fmt.Sprintf("REJECTED | key='%s' | retry_after=%.3fs", key, res.WaitTimeSeconds))
		}
	}
}

func (s *UIState) handleStress(w *app.Window) {
	if !s.stressLock.CompareAndSwap(false, true) {
		s.addLog("INFO: Concurrent stress test already running.")
		return
	}

	s.setStatus("Running 32-Goroutine Stress Test...", colPrimary)
	s.addLog("STRESS   | Launching 32 concurrent goroutines (1,024 requests)...")

	mgr := s.getManager()
	go func() {
		defer s.stressLock.Store(false)

		total, allowed, elapsed := runStress(mgr)
		elapsedMs := float64(elapsed.Microseconds()) / 1000.0

		s.setStatus(fmt.Sprintf("Stress test completed in %.2f ms", elapsedMs), colSuccess)
		s.addLog(fmt.Sprintf("COMPLETE | %.2f ms | Total: %d | Allowed: %d | Rejected: %d",
			elapsedMs, total, allowed, total-allowed))
		w.Invalidate()
	}()
}

// runStress fires stressWorkers goroutines at the manager, each sending
// stressPerWorker single-token requests spread over stressKeys.
func runStress(mgr *limiter.RateLimiterManager) (total, allowed int, elapsed time.Duration) {
	start := time.Now()

	var wg sync.WaitGroup
	var ok atomic.Int64

	for id := 0; id < stressWorkers; id++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for i := 0; i < stressPerWorker; i++ {
				k := stressKeys[(workerID+i)%len(stressKeys)]
				res, err := mgr.AllowRequest(k, 1.0)
				if err == nil && res.Allowed {
					ok.Add(1)
				}
			}
		}(id)
	}
	wg.Wait()

	return stressWorkers * stressPerWorker, int(ok.Load()), time.Since(start)
}

func (s *UIState) handleRefill() {
	key := s.currentKey()
	if err := s.getManager().ResetBucket(key); err != nil {
		s.setStatus("Refill error: "+err.Error(), colDanger)
		s.addLog("ERROR: " + err.Error())
		return
	}
	s.setStatus(fmt.Sprintf("Bucket '%s' refilled to capacity", key), colSuccess)
	s.addLog(fmt.Sprintf("REFILLED | key='%s' restored to full capacity", key))
}

func (s *UIState) handleDelete() {
	key := s.currentKey()
	if err := s.getManager().RemoveBucket(key); err != nil {
		s.setStatus("Delete error: "+err.Error(), colDanger)
		s.addLog("ERROR: " + err.Error())
		return
	}
	s.setStatus(fmt.Sprintf("Deleted bucket '%s'", key), colWarning)
	s.addLog(fmt.Sprintf("DELETED  | key='%s' removed from registry", key))
}

func (s *UIState) handleSave() {
	if err := s.getManager().SaveToFile(s.stateFile); err != nil {
		s.setStatus("Save error: "+err.Error(), colDanger)
		s.addLog("ERROR: " + err.Error())
		return
	}
	s.setStatus("State persisted atomically to JSON", colSuccess)
	s.addLog(fmt.Sprintf("PERSIST  | Atomic snapshot saved to '%s'", s.stateFile))
}

func (s *UIState) handleLoad() {
	loaded, err := limiter.LoadFromFile(s.stateFile)
	if err != nil {
		s.setStatus("Load error: "+err.Error(), colDanger)
		s.addLog("ERROR: " + err.Error())
		return
	}
	s.setManager(loaded)

	s.setStatus("State loaded with downtime recovery", colPrimary)
	s.addLog(fmt.Sprintf("RECOVER  | Loaded snapshot from '%s' with elapsed refill", s.stateFile))
}
