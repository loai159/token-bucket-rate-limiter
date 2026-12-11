package main

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/font"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"token-bucket-go/limiter"
)

var (
	colBg       = color.NRGBA{R: 15, G: 23, B: 42, A: 255}
	colCard     = color.NRGBA{R: 30, G: 41, B: 59, A: 255}
	colInputBg  = color.NRGBA{R: 15, G: 23, B: 42, A: 255}
	colPrimary  = color.NRGBA{R: 14, G: 165, B: 233, A: 255}
	colSuccess  = color.NRGBA{R: 34, G: 197, B: 94, A: 255}
	colWarning  = color.NRGBA{R: 245, G: 158, B: 11, A: 255}
	colDanger   = color.NRGBA{R: 239, G: 68, B: 68, A: 255}
	colNeutral  = color.NRGBA{R: 71, G: 85, B: 105, A: 255}
	colTextMain = color.NRGBA{R: 248, G: 250, B: 252, A: 255}
	colTextSub  = color.NRGBA{R: 148, G: 163, B: 184, A: 255}
)

type BucketRow struct {
	Key       string
	Available string
	Capacity  string
	Rate      string
	Total     string
	Allowed   string
	Rejected  string
	DropRate  string
}

type UIState struct {
	mu         sync.RWMutex
	manager    *limiter.RateLimiterManager
	stateFile  string
	stressLock atomic.Bool

	keyEditor  widget.Editor
	capEditor  widget.Editor
	rateEditor widget.Editor
	costEditor widget.Editor

	createBtn   widget.Clickable
	sendOneBtn  widget.Clickable
	burstBtn    widget.Clickable
	stressBtn   widget.Clickable
	refillBtn   widget.Clickable
	deleteBtn   widget.Clickable
	saveBtn     widget.Clickable
	loadBtn     widget.Clickable
	clearLogBtn widget.Clickable

	rowClicks []widget.Clickable
	tableList widget.List
	logList   widget.List

	logMu     sync.Mutex
	logs      []string
	statusMsg string
	statusCol color.NRGBA
}

func newUIState(mgr *limiter.RateLimiterManager) *UIState {
	s := &UIState{
		manager:   mgr,
		stateFile: "data/limiter_state.json",
		statusMsg: "Ready — Thread-Safe Token Bucket Engine Active",
		statusCol: colSuccess,
	}
	s.keyEditor.SingleLine = true
	s.keyEditor.SetText("user_101")

	s.capEditor.SingleLine = true
	s.capEditor.SetText("10")

	s.rateEditor.SingleLine = true
	s.rateEditor.SetText("2")

	s.costEditor.SingleLine = true
	s.costEditor.SetText("1")

	s.tableList.Axis = layout.Vertical
	s.logList.Axis = layout.Vertical

	s.addLog("Engine initialized. Default buckets 'api_gateway' and 'auth_service' loaded.")
	return s
}

func (s *UIState) addLog(msg string) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	ts := time.Now().Format("15:04:05")
	s.logs = append(s.logs, fmt.Sprintf("[%s] %s", ts, msg))
	if len(s.logs) > 200 {
		s.logs = s.logs[len(s.logs)-200:]
	}
	s.logList.Position.BeforeEnd = false
}

func (s *UIState) setStatus(msg string, col color.NRGBA) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	s.statusMsg = msg
	s.statusCol = col
}

func (s *UIState) getStatus() (string, color.NRGBA) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	return s.statusMsg, s.statusCol
}

func (s *UIState) handleCreate() {
	key := strings.TrimSpace(s.keyEditor.Text())
	capVal, err1 := strconv.ParseFloat(strings.TrimSpace(s.capEditor.Text()), 64)
	rateVal, err2 := strconv.ParseFloat(strings.TrimSpace(s.rateEditor.Text()), 64)

	if key == "" || err1 != nil || err2 != nil {
		s.setStatus("Invalid bucket parameters", colDanger)
		s.addLog("ERROR: Enter valid Key, Capacity (>0), and Refill Rate (>0).")
		return
	}

	s.mu.RLock()
	mgr := s.manager
	s.mu.RUnlock()

	if err := mgr.CreateBucket(key, capVal, rateVal, true); err != nil {
		s.setStatus("Create failed: "+err.Error(), colDanger)
		s.addLog("ERROR: " + err.Error())
		return
	}

	s.setStatus(fmt.Sprintf("Bucket '%s' configured", key), colSuccess)
	s.addLog(fmt.Sprintf("CREATED/UPDATED | key='%s' | cap=%.1f | rate=%.1f/s", key, capVal, rateVal))
}

func (s *UIState) handleSend(count int) {
	key := strings.TrimSpace(s.keyEditor.Text())
	cost, err := strconv.ParseFloat(strings.TrimSpace(s.costEditor.Text()), 64)
	if key == "" || err != nil || cost <= 0 {
		s.setStatus("Invalid request parameters", colDanger)
		s.addLog("ERROR: Provide valid Key and positive Token Cost.")
		return
	}

	s.mu.RLock()
	mgr := s.manager
	s.mu.RUnlock()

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

	go func() {
		defer s.stressLock.Store(false)

		s.mu.RLock()
		mgr := s.manager
		s.mu.RUnlock()

		const workers = 32
		const perWorker = 32
		keys := []string{"stress_edge_1", "stress_edge_2", "stress_edge_3", "stress_edge_4"}

		start := time.Now()
		var wg sync.WaitGroup
		var allowed atomic.Int64

		for id := 0; id < workers; id++ {
			wg.Add(1)
			go func(workerID int) {
				defer wg.Done()
				for i := 0; i < perWorker; i++ {
					k := keys[(workerID+i)%len(keys)]
					res, err := mgr.AllowRequest(k, 1.0)
					if err == nil && res.Allowed {
						allowed.Add(1)
					}
				}
			}(id)
		}
		wg.Wait()

		elapsedMs := float64(time.Since(start).Microseconds()) / 1000.0
		total := workers * perWorker
		okCount := int(allowed.Load())

		s.setStatus(fmt.Sprintf("Stress test completed in %.2f ms", elapsedMs), colSuccess)
		s.addLog(fmt.Sprintf("COMPLETE | %.2f ms | Total: %d | Allowed: %d | Rejected: %d",
			elapsedMs, total, okCount, total-okCount))
		w.Invalidate()
	}()
}

func (s *UIState) handleRefill() {
	key := strings.TrimSpace(s.keyEditor.Text())
	s.mu.RLock()
	mgr := s.manager
	s.mu.RUnlock()

	if err := mgr.ResetBucket(key); err != nil {
		s.setStatus("Refill error: "+err.Error(), colDanger)
		s.addLog("ERROR: " + err.Error())
		return
	}
	s.setStatus(fmt.Sprintf("Bucket '%s' refilled to capacity", key), colSuccess)
	s.addLog(fmt.Sprintf("REFILLED | key='%s' restored to full capacity", key))
}

func (s *UIState) handleDelete() {
	key := strings.TrimSpace(s.keyEditor.Text())
	s.mu.RLock()
	mgr := s.manager
	s.mu.RUnlock()

	if err := mgr.RemoveBucket(key); err != nil {
		s.setStatus("Delete error: "+err.Error(), colDanger)
		s.addLog("ERROR: " + err.Error())
		return
	}
	s.setStatus(fmt.Sprintf("Deleted bucket '%s'", key), colWarning)
	s.addLog(fmt.Sprintf("DELETED  | key='%s' removed from registry", key))
}

func (s *UIState) handleSave() {
	s.mu.RLock()
	mgr := s.manager
	s.mu.RUnlock()

	if err := mgr.SaveToFile(s.stateFile); err != nil {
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
	s.mu.Lock()
	s.manager = loaded
	s.mu.Unlock()

	s.setStatus("State loaded with downtime recovery", colPrimary)
	s.addLog(fmt.Sprintf("RECOVER  | Loaded snapshot from '%s' with elapsed refill", s.stateFile))
}

func fillBg(gtx layout.Context, col color.NRGBA, radius unit.Dp) {
	rr := gtx.Dp(radius)
	rect := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, rr)
	paint.FillShape(gtx.Ops, col, rect.Op(gtx.Ops))
}

func drawCard(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			fillBg(gtx, colCard, 8)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(12).Layout(gtx, w)
		}),
	)
}

func styledBtn(th *material.Theme, clk *widget.Clickable, label string, bg color.NRGBA) material.ButtonStyle {
	btn := material.Button(th, clk, label)
	btn.Background = bg
	btn.Color = colTextMain
	btn.CornerRadius = 6
	btn.TextSize = 13
	btn.Inset = layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}
	return btn
}

func styledInput(th *material.Theme, ed *widget.Editor, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Stack{}.Layout(gtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				fillBg(gtx, colInputBg, 5)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 7, Bottom: 7, Left: 9, Right: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					e := material.Editor(th, ed, hint)
					e.Color = colTextMain
					e.HintColor = colTextSub
					e.TextSize = 13
					return e.Layout(gtx)
				})
			}),
		)
	}
}

func run(w *app.Window) error {
	mgr, err := limiter.NewRateLimiterManager(10.0, 2.0)
	if err != nil {
		return err
	}
	_ = mgr.CreateBucket("api_gateway", 10.0, 2.0, true)
	_ = mgr.CreateBucket("auth_service", 5.0, 1.0, true)

	state := newUIState(mgr)
	th := material.NewTheme()
	th.Fg = colTextMain
	th.Bg = colCard

	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			w.Invalidate()
		}
	}()

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)

			if state.createBtn.Clicked(gtx) {
				state.handleCreate()
			}
			if state.sendOneBtn.Clicked(gtx) {
				state.handleSend(1)
			}
			if state.burstBtn.Clicked(gtx) {
				state.handleSend(5)
			}
			if state.stressBtn.Clicked(gtx) {
				state.handleStress(w)
			}
			if state.refillBtn.Clicked(gtx) {
				state.handleRefill()
			}
			if state.deleteBtn.Clicked(gtx) {
				state.handleDelete()
			}
			if state.saveBtn.Clicked(gtx) {
				state.handleSave()
			}
			if state.loadBtn.Clicked(gtx) {
				state.handleLoad()
			}
			if state.clearLogBtn.Clicked(gtx) {
				state.logMu.Lock()
				state.logs = nil
				state.logMu.Unlock()
			}

			paint.Fill(gtx.Ops, colBg)

			state.mu.RLock()
			metrics := state.manager.GetAllMetrics()
			state.mu.RUnlock()

			sort.Slice(metrics, func(i, j int) bool {
				return metrics[i].Key < metrics[j].Key
			})

			if len(state.rowClicks) < len(metrics) {
				state.rowClicks = make([]widget.Clickable, len(metrics))
			}

			var totalReq, totalAllowed, totalRejected uint64
			rows := make([]BucketRow, len(metrics))
			for i, m := range metrics {
				totalReq += m.TotalRequests
				totalAllowed += m.AllowedRequests
				totalRejected += m.RejectedRequests
				drop := 0.0
				if m.TotalRequests > 0 {
					drop = (float64(m.RejectedRequests) / float64(m.TotalRequests)) * 100.0
				}
				rows[i] = BucketRow{
					Key:       m.Key,
					Available: fmt.Sprintf("%.2f", m.CurrentTokens),
					Capacity:  fmt.Sprintf("%.1f", m.Capacity),
					Rate:      fmt.Sprintf("%.1f/s", m.RefillRate),
					Total:     strconv.FormatUint(m.TotalRequests, 10),
					Allowed:   strconv.FormatUint(m.AllowedRequests, 10),
					Rejected:  strconv.FormatUint(m.RejectedRequests, 10),
					DropRate:  fmt.Sprintf("%.1f%%", drop),
				}
				if state.rowClicks[i].Clicked(gtx) {
					state.keyEditor.SetText(m.Key)
				}
			}

			layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := material.H6(th, "TOKEN BUCKET RATE LIMITER")
									lbl.Color = colPrimary
									lbl.Font.Weight = font.Bold
									return lbl.Layout(gtx)
								}),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Dimensions{Size: image.Point{X: gtx.Constraints.Max.X}}
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									msg, col := state.getStatus()
									lbl := material.Body2(th, msg)
									lbl.Color = col
									lbl.Font.Weight = font.Bold
									return lbl.Layout(gtx)
								}),
							)
						})
					}),

					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Max.X = gtx.Dp(290)
								gtx.Constraints.Min.X = gtx.Dp(290)
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return drawCard(gtx, func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													l := material.Body1(th, "Bucket Configuration")
													l.Font.Weight = font.Bold
													return l.Layout(gtx)
												}),
												layout.Rigid(layout.Spacer{Height: 8}.Layout),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													l := material.Caption(th, "Client / Key ID")
													l.Color = colTextSub
													return l.Layout(gtx)
												}),
												layout.Rigid(styledInput(th, &state.keyEditor, "e.g. user_101")),
												layout.Rigid(layout.Spacer{Height: 6}.Layout),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													l := material.Caption(th, "Max Capacity (Tokens)")
													l.Color = colTextSub
													return l.Layout(gtx)
												}),
												layout.Rigid(styledInput(th, &state.capEditor, "10")),
												layout.Rigid(layout.Spacer{Height: 6}.Layout),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													l := material.Caption(th, "Refill Rate (Tokens/sec)")
													l.Color = colTextSub
													return l.Layout(gtx)
												}),
												layout.Rigid(styledInput(th, &state.rateEditor, "2")),
												layout.Rigid(layout.Spacer{Height: 10}.Layout),
												layout.Rigid(styledBtn(th, &state.createBtn, "Create / Update Bucket", colPrimary).Layout),
											)
										})
									}),
									layout.Rigid(layout.Spacer{Height: 10}.Layout),

									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return drawCard(gtx, func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													l := material.Body1(th, "Traffic Simulator")
													l.Font.Weight = font.Bold
													return l.Layout(gtx)
												}),
												layout.Rigid(layout.Spacer{Height: 6}.Layout),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													l := material.Caption(th, "Request Token Cost")
													l.Color = colTextSub
													return l.Layout(gtx)
												}),
												layout.Rigid(styledInput(th, &state.costEditor, "1")),
												layout.Rigid(layout.Spacer{Height: 8}.Layout),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
														layout.Flexed(1, styledBtn(th, &state.sendOneBtn, "Send 1 Req", colSuccess).Layout),
														layout.Rigid(layout.Spacer{Width: 6}.Layout),
														layout.Flexed(1, styledBtn(th, &state.burstBtn, "Burst (5x)", colNeutral).Layout),
													)
												}),
												layout.Rigid(layout.Spacer{Height: 6}.Layout),
												layout.Rigid(styledBtn(th, &state.stressBtn, "32-Goroutine Stress Test", colWarning).Layout),
											)
										})
									}),
									layout.Rigid(layout.Spacer{Height: 10}.Layout),

									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return drawCard(gtx, func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													l := material.Body1(th, "Bucket & Persistence")
													l.Font.Weight = font.Bold
													return l.Layout(gtx)
												}),
												layout.Rigid(layout.Spacer{Height: 8}.Layout),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
														layout.Flexed(1, styledBtn(th, &state.refillBtn, "Refill Full", colNeutral).Layout),
														layout.Rigid(layout.Spacer{Width: 6}.Layout),
														layout.Flexed(1, styledBtn(th, &state.deleteBtn, "Delete Key", colDanger).Layout),
													)
												}),
												layout.Rigid(layout.Spacer{Height: 6}.Layout),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
														layout.Flexed(1, styledBtn(th, &state.saveBtn, "Save JSON", colPrimary).Layout),
														layout.Rigid(layout.Spacer{Width: 6}.Layout),
														layout.Flexed(1, styledBtn(th, &state.loadBtn, "Load JSON", colNeutral).Layout),
													)
												}),
											)
										})
									}),
								)
							}),

							layout.Rigid(layout.Spacer{Width: 12}.Layout),

							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Flexed(0.58, func(gtx layout.Context) layout.Dimensions {
										return drawCard(gtx, func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
														layout.Rigid(func(gtx layout.Context) layout.Dimensions {
															l := material.Body1(th, "Live Rate Limiter Metrics")
															l.Font.Weight = font.Bold
															return l.Layout(gtx)
														}),
														layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
															return layout.Dimensions{Size: image.Point{X: gtx.Constraints.Max.X}}
														}),
														layout.Rigid(func(gtx layout.Context) layout.Dimensions {
															summary := fmt.Sprintf("Buckets: %d | Total: %d | Allowed: %d | Rejected: %d",
																len(rows), totalReq, totalAllowed, totalRejected)
															l := material.Caption(th, summary)
															l.Color = colTextSub
															return l.Layout(gtx)
														}),
													)
												}),
												layout.Rigid(layout.Spacer{Height: 8}.Layout),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return renderTableRow(th, colPrimary, true,
														"Key ID", "Available", "Capacity", "Rate/s", "Total", "Allowed", "Rejected", "Drop %")(gtx)
												}),
												layout.Rigid(layout.Spacer{Height: 4}.Layout),
												layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
													return material.List(th, &state.tableList).Layout(gtx, len(rows), func(gtx layout.Context, idx int) layout.Dimensions {
														r := rows[idx]
														return state.rowClicks[idx].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
															return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx,
																renderTableRow(th, colTextMain, false,
																	r.Key, r.Available, r.Capacity, r.Rate, r.Total, r.Allowed, r.Rejected, r.DropRate))
														})
													})
												}),
											)
										})
									}),

									layout.Rigid(layout.Spacer{Height: 10}.Layout),

									layout.Flexed(0.42, func(gtx layout.Context) layout.Dimensions {
										return drawCard(gtx, func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
														layout.Rigid(func(gtx layout.Context) layout.Dimensions {
															l := material.Body1(th, "Real-Time Event Stream")
															l.Font.Weight = font.Bold
															return l.Layout(gtx)
														}),
														layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
															return layout.Dimensions{Size: image.Point{X: gtx.Constraints.Max.X}}
														}),
														layout.Rigid(styledBtn(th, &state.clearLogBtn, "Clear Log", colNeutral).Layout),
													)
												}),
												layout.Rigid(layout.Spacer{Height: 6}.Layout),
												layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
													state.logMu.Lock()
													logsCopy := append([]string(nil), state.logs...)
													state.logMu.Unlock()

													return material.List(th, &state.logList).Layout(gtx, len(logsCopy), func(gtx layout.Context, idx int) layout.Dimensions {
														line := logsCopy[idx]
														col := colTextSub
														if strings.Contains(line, "ALLOWED") || strings.Contains(line, "COMPLETE") || strings.Contains(line, "PERSIST") {
															col = colSuccess
														} else if strings.Contains(line, "REJECTED") || strings.Contains(line, "DELETED") {
															col = colWarning
														} else if strings.Contains(line, "ERROR") {
															col = colDanger
														}
														lbl := material.Caption(th, line)
														lbl.Color = col
														return lbl.Layout(gtx)
													})
												}),
											)
										})
									}),
								)
							}),
						)
					}),
				)
			})

			e.Frame(gtx.Ops)
		}
	}
}

func renderTableRow(th *material.Theme, col color.NRGBA, bold bool, cols ...string) layout.Widget {
	weights := []float32{2.0, 1.1, 1.1, 1.1, 0.9, 1.0, 1.0, 1.0}
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(cols))
		for i, c := range cols {
			textVal := c
			w := weights[i]
			children[i] = layout.Flexed(w, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Body2(th, textVal)
				lbl.Color = col
				if bold {
					lbl.Font.Weight = font.Bold
				}
				return lbl.Layout(gtx)
			})
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
	}
}

func main() {
	go func() {
		w := new(app.Window)
		w.Option(
			app.Title("Token Bucket Rate Limiter — Systems Control Panel"),
			app.Size(unit.Dp(1140), unit.Dp(690)),
		)
		if err := run(w); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}
