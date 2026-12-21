package ui

import (
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"token-bucket-go/limiter"
)

const refreshInterval = 200 * time.Millisecond

// newDefaultManager builds the limiter engine with the two sample buckets
// shown when the application starts.
func newDefaultManager() (*limiter.RateLimiterManager, error) {
	mgr, err := limiter.NewRateLimiterManager(10.0, 2.0)
	if err != nil {
		return nil, err
	}
	if err := mgr.CreateBucket("api_gateway", 10.0, 2.0, true); err != nil {
		return nil, err
	}
	if err := mgr.CreateBucket("auth_service", 5.0, 1.0, true); err != nil {
		return nil, err
	}
	return mgr, nil
}

// startRefreshTicker asks the window to redraw periodically so the live
// metrics table keeps updating even without user input.
func startRefreshTicker(w *app.Window) {
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	for range ticker.C {
		w.Invalidate()
	}
}

// run owns the window event loop: it wires input, then draws one frame.
func Run(w *app.Window) error {
	mgr, err := newDefaultManager()
	if err != nil {
		return err
	}

	state := newUIState(mgr)
	th := newTheme()
	go startRefreshTicker(w)

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)

			state.processInput(gtx, w)

			paint.Fill(gtx.Ops, colBg)
			state.layoutRoot(gtx, th)

			e.Frame(gtx.Ops)
		}
	}
}

// processInput dispatches button clicks of the current frame to handlers.
func (s *UIState) processInput(gtx layout.Context, w *app.Window) {
	if s.createBtn.Clicked(gtx) {
		s.handleCreate()
	}
	if s.sendOneBtn.Clicked(gtx) {
		s.handleSend(1)
	}
	if s.burstBtn.Clicked(gtx) {
		s.handleSend(burstSize)
	}
	if s.stressBtn.Clicked(gtx) {
		s.handleStress(w)
	}
	if s.refillBtn.Clicked(gtx) {
		s.handleRefill()
	}
	if s.deleteBtn.Clicked(gtx) {
		s.handleDelete()
	}
	if s.saveBtn.Clicked(gtx) {
		s.handleSave()
	}
	if s.loadBtn.Clicked(gtx) {
		s.handleLoad()
	}
	if s.clearLogBtn.Clicked(gtx) {
		s.clearLogs()
	}
}
