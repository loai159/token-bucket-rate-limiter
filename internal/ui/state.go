package ui

import (
	"fmt"
	"image/color"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"token-bucket-go/limiter"
)

const (
	defaultStateFile = "data/limiter_state.json"
	maxLogLines      = 200
)

// UIState holds everything the UI needs: the limiter engine, the input
// widgets, the event log and the status line.
type UIState struct {
	mu         sync.RWMutex // guards manager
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

	logMu     sync.Mutex // guards logs, statusMsg, statusCol
	logs      []string
	statusMsg string
	statusCol color.NRGBA
}

func newUIState(mgr *limiter.RateLimiterManager) *UIState {
	s := &UIState{
		manager:   mgr,
		stateFile: defaultStateFile,
		statusMsg: "Ready — Thread-Safe Token Bucket Engine Active",
		statusCol: colSuccess,
	}
	initEditor(&s.keyEditor, "user_101")
	initEditor(&s.capEditor, "10")
	initEditor(&s.rateEditor, "2")
	initEditor(&s.costEditor, "1")

	s.tableList.Axis = layout.Vertical
	s.logList.Axis = layout.Vertical

	s.addLog("Engine initialized. Default buckets 'api_gateway' and 'auth_service' loaded.")
	return s
}

func initEditor(ed *widget.Editor, text string) {
	ed.SingleLine = true
	ed.SetText(text)
}

// --- engine access -------------------------------------------------------

func (s *UIState) getManager() *limiter.RateLimiterManager {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.manager
}

func (s *UIState) setManager(m *limiter.RateLimiterManager) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.manager = m
}

// currentKey returns the trimmed bucket key typed in the key field.
func (s *UIState) currentKey() string {
	return strings.TrimSpace(s.keyEditor.Text())
}

// --- log & status --------------------------------------------------------

func (s *UIState) addLog(msg string) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	ts := time.Now().Format("15:04:05")
	s.logs = append(s.logs, fmt.Sprintf("[%s] %s", ts, msg))
	if len(s.logs) > maxLogLines {
		s.logs = s.logs[len(s.logs)-maxLogLines:]
	}
	s.logList.Position.BeforeEnd = false
}

func (s *UIState) clearLogs() {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	s.logs = nil
}

func (s *UIState) snapshotLogs() []string {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	return append([]string(nil), s.logs...)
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
