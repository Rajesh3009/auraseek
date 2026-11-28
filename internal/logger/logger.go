package logger

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
}

type CrashReport struct {
	Timestamp  time.Time `json:"timestamp"`
	Error      string    `json:"error"`
	StackTrace string    `json:"stack_trace"`
	Context    string    `json:"context,omitempty"`
}

type Hub struct {
	mu           sync.RWMutex
	maxEntries   int
	entries      []LogEntry
	crashes      []CrashReport
	broadcasters map[chan LogEntry]struct{}
	stdoutWriter io.Writer
}

var globalHub *Hub
var once sync.Once

func GetHub() *Hub {
	once.Do(func() {
		globalHub = &Hub{
			maxEntries:   500,
			entries:      make([]LogEntry, 0, 500),
			crashes:      make([]CrashReport, 0, 50),
			broadcasters: make(map[chan LogEntry]struct{}),
			stdoutWriter: os.Stdout,
		}
	})
	return globalHub
}

// Write implements io.Writer to intercept standard log package output
func (h *Hub) Write(p []byte) (n int, err error) {
	msg := strings.TrimRight(string(p), "\r\n")
	if msg == "" {
		return len(p), nil
	}

	level := "INFO"
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "error") || strings.Contains(lower, "failed") {
		level = "ERROR"
	} else if strings.Contains(lower, "warning") || strings.Contains(lower, "warn") {
		level = "WARN"
	} else if strings.Contains(lower, "panic") || strings.Contains(lower, "crash") {
		level = "FATAL"
	}

	entry := LogEntry{
		Timestamp: time.Now(),
		Level:     level,
		Message:   msg,
	}

	h.mu.Lock()
	if len(h.entries) >= h.maxEntries {
		h.entries = h.entries[1:]
	}
	h.entries = append(h.entries, entry)

	// Broadcast to active SSE listeners
	for ch := range h.broadcasters {
		select {
		case ch <- entry:
		default:
			// Non-blocking drop if channel full
		}
	}
	h.mu.Unlock()

	if h.stdoutWriter != nil {
		return h.stdoutWriter.Write(p)
	}
	return len(p), nil
}

func (h *Hub) GetRecentLogs(limit int) []LogEntry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if limit <= 0 || limit > len(h.entries) {
		limit = len(h.entries)
	}

	start := len(h.entries) - limit
	out := make([]LogEntry, limit)
	copy(out, h.entries[start:])
	return out
}

func (h *Hub) ClearLogs() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.entries = make([]LogEntry, 0, h.maxEntries)
}

func (h *Hub) RecordCrash(ctx string, r any) CrashReport {
	stack := string(debug.Stack())
	report := CrashReport{
		Timestamp:  time.Now(),
		Error:      fmt.Sprintf("%v", r),
		StackTrace: stack,
		Context:    ctx,
	}

	h.mu.Lock()
	if len(h.crashes) >= 50 {
		h.crashes = h.crashes[1:]
	}
	h.crashes = append(h.crashes, report)
	h.mu.Unlock()

	// Also log into standard entries
	crashMsg := fmt.Sprintf("[CRASH RECOVERY] [%s]: %v\n%s", ctx, r, stack)
	_, _ = h.Write([]byte(crashMsg))

	return report
}

func (h *Hub) GetCrashes() []CrashReport {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make([]CrashReport, len(h.crashes))
	copy(out, h.crashes)
	return out
}

func (h *Hub) ClearCrashes() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.crashes = make([]CrashReport, 0, 50)
}

func (h *Hub) Subscribe() (chan LogEntry, func()) {
	ch := make(chan LogEntry, 100)
	h.mu.Lock()
	h.broadcasters[ch] = struct{}{}
	h.mu.Unlock()

	unsubscribe := func() {
		h.mu.Lock()
		delete(h.broadcasters, ch)
		close(ch)
		h.mu.Unlock()
	}
	return ch, unsubscribe
}
