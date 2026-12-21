# Token Bucket Rate Limiter Library (#60)

A thread-safe, persistent **Token Bucket** rate limiter implemented in Go (`token-bucket-go`), featuring atomic JSON state persistence with downtime recovery and a real-time graphical control panel built with `gioui.org`.

## Key Features
- **Token Bucket Algorithm**: Supports configurable capacity (`Capacity`) and refill rate (`RefillRate`), handles burst requests within bucket capacity, and calculates wait times when requests are rate-limited.
- **Concurrent Multi-Bucket Management**: Manages multiple client/endpoint keys safely under concurrent access using mutex synchronization (`sync.Mutex` / `sync.RWMutex`).
- **Atomic Persistence & Downtime Recovery**: Persists state to JSON (`data/limiter_state.json`) using temporary files, `fsync`, and atomic rename, then restores buckets while accounting for elapsed downtime.
- **Real-Time GUI Control Panel**: Provides an interactive desktop UI (`internal/ui`) built with Gio (`gioui.org`) to create/update buckets, send single or burst requests, run a 32-goroutine stress test, manage keys, and save/load snapshots.

## Project Structure
```text
token-bucket-go/
├── data/                     # created at runtime on first Save
│   └── limiter_state.json    # Persisted rate limiter state snapshot
├── internal/
│   └── ui/                   # Gio-based GUI control panel
│       ├── app.go            # Window event loop, Run(w), and input dispatch
│       ├── handlers.go       # Button actions, 32-goroutine stress test, Save/Load
│       ├── state.go          # UI state, event log, and status line
│       ├── theme.go          # Color palette and theme
│       ├── view.go           # Layout: cards, live metrics table, event log
│       ├── viewmodel.go      # Metrics table rows and totals
│       └── widgets.go        # Reusable UI components (cards, buttons, inputs)
├── limiter/
│   ├── bucket.go             # Core TokenBucket logic and RateLimiterManager
│   ├── errors.go             # Sentinel and domain-specific errors
│   ├── limiter_test.go       # Unit, concurrency, and persistence tests
│   └── persistence.go        # Atomic JSON save/load and downtime token recovery
├── go.mod                    # Go module definition (token-bucket-go)
├── go.sum                    # Dependency checksums
├── main.go                   # Application entry point (delegates to ui.Run)
└── rate-limiter.exe          # Windows build output (ignored by git)
```

## Prerequisites
- **Go** (1.27.4) installed and configured in your `PATH`.
- Internet access on first build/run to download Go module dependencies (`gioui.org`).
- Optional (for `-race` on Windows): `CGO_ENABLED=1` with a C compiler (e.g., MinGW-w64 / GCC).

## Setup
Download and tidy module dependencies from the project root (`token-bucket-go/`):

```powershell
go mod tidy
```

## Running Tests
Run the unit, concurrency, and persistence tests inside `limiter`:

```powershell
go test -v ./limiter
```

With the race detector (requires CGO + C compiler):

```powershell
go test -v -race ./limiter
```

## Running the GUI Application
Run directly from source:

```powershell
go run .
```

Or compile a standalone Windows executable:

```powershell
go build -o rate-limiter.exe .
.\rate-limiter.exe
```

## Default Configuration & Usage
- **Default Engine Settings**: Initializes with a default capacity of `10.0` tokens and a refill rate of `2.0` tokens/sec, pre-loading sample buckets (`api_gateway` and `auth_service`).
- **GUI Controls**:
  - **Bucket Configuration**: Create or update a bucket by specifying its `Key ID`, `Max Capacity`, and `Refill Rate`.
  - **Traffic Simulator**: Send a single request (`1x`), trigger a burst (`5x`), or launch a **32-Goroutine Stress Test** (1,024 concurrent requests).
  - **Bucket & Persistence**: Refill a bucket to full capacity, delete a key, or save/load the engine state to `data/limiter_state.json`.