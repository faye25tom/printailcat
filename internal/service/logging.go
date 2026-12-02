package service

import (
	"bytes"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/faye25tom/printailcat/internal/config"
)

const (
	maxLogLines    = 300
	maxLogFileSize = 2 << 20 // 2 MiB
)

type logRingBuffer struct {
	mu      sync.Mutex
	lines   []string
	pending string
}

func (b *logRingBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	text := b.pending + string(bytes.ReplaceAll(p, []byte("\r\n"), []byte("\n")))
	parts := strings.Split(text, "\n")
	b.pending = parts[len(parts)-1]
	for _, line := range parts[:len(parts)-1] {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		b.lines = append(b.lines, line)
	}
	if len(b.lines) > maxLogLines {
		b.lines = append([]string(nil), b.lines[len(b.lines)-maxLogLines:]...)
	}
	return len(p), nil
}

func (b *logRingBuffer) Snapshot() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, 0, len(b.lines)+1)
	out = append(out, b.lines...)
	if strings.TrimSpace(b.pending) != "" {
		out = append(out, b.pending)
	}
	return out
}

var (
	loggingOnce sync.Once
	logRing     = &logRingBuffer{}
	logFilePath string
	logFileMu   sync.Mutex
	logFilePtr  *os.File
)

// InitLogging configures standard library logging to write into a bounded
// in-memory ring buffer, <configDir>/printailcat.log, and optionally stderr.
func InitLogging(alsoStderr bool) (string, func()) {
	loggingOnce.Do(func() {
		dir, err := config.Dir()
		if err == nil && dir != "" {
			if mkErr := os.MkdirAll(dir, 0o700); mkErr == nil {
				p := filepath.Join(dir, "printailcat.log")
				if st, stErr := os.Stat(p); stErr == nil && st.Size() > maxLogFileSize {
					_ = os.Remove(p)
				}
				f, openErr := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
				if openErr == nil {
					logFileMu.Lock()
					logFilePath = p
					logFilePtr = f
					logFileMu.Unlock()
				}
			}
		}

		writers := []io.Writer{logRing}
		logFileMu.Lock()
		if logFilePtr != nil {
			writers = append(writers, logFilePtr)
		}
		logFileMu.Unlock()
		if alsoStderr {
			writers = append(writers, os.Stderr)
		}

		log.SetFlags(log.LstdFlags | log.Lmicroseconds)
		log.SetOutput(io.MultiWriter(writers...))
	})

	cleanup := func() {
		logFileMu.Lock()
		f := logFilePtr
		logFilePtr = nil
		logFileMu.Unlock()
		if f != nil {
			_ = f.Close()
		}
	}
	return LogFilePath(), cleanup
}

// RecentLogs returns the most recent log lines captured in memory.
func RecentLogs() []string {
	return logRing.Snapshot()
}

// LogFilePath returns the active log file path, if file logging succeeded.
func LogFilePath() string {
	logFileMu.Lock()
	defer logFileMu.Unlock()
	return logFilePath
}
