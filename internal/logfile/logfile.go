// Package logfile provides a lightweight, append-only file logger for
// recording dockupdate lifecycle events and full error output.
package logfile

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DefaultPath returns the default log file path in the user's cache directory,
// falling back to the system temp directory if unavailable.
func DefaultPath() string {
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "dockupdate", "dockupdate.log")
	}
	return filepath.Join(os.TempDir(), "dockupdate.log")
}

// Logger writes timestamped, human-readable entries to an underlying writer.
// A nil *Logger is safe to use and discards all entries.
type Logger struct {
	mu     sync.Mutex
	w      io.Writer
	closer io.Closer
	path   string
	now    func() time.Time
}

// Open opens (or creates) the log file at path in append mode, creating any
// missing parent directories.
func Open(path string) (*Logger, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create log dir: %w", err)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}
	return &Logger{
		w:      f,
		closer: f,
		path:   path,
		now:    time.Now,
	}, nil
}

// New creates a Logger writing to w with an optional display path.
func New(w io.Writer, path string) *Logger {
	return &Logger{
		w:    w,
		path: path,
		now:  time.Now,
	}
}

// Nop returns a Logger that discards all output.
func Nop() *Logger {
	return &Logger{}
}

// Path returns the path of the log file, or "" when logging is disabled.
func (l *Logger) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Close closes the underlying log file if owned by the Logger.
func (l *Logger) Close() error {
	if l == nil || l.closer == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	err := l.closer.Close()
	l.closer = nil
	l.w = nil
	return err
}

// Info logs an informational event with optional key-value pairs.
func (l *Logger) Info(msg string, kv ...any) {
	l.write("INFO", msg, nil, kv...)
}

// Error logs an error event with optional key-value pairs and full indented
// error text so multiline output (such as compose stderr) remains readable.
func (l *Logger) Error(msg string, err error, kv ...any) {
	l.write("ERROR", msg, err, kv...)
}

func (l *Logger) write(level, msg string, err error, kv ...any) {
	if l == nil || l.w == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.w == nil {
		return
	}

	nowFn := l.now
	if nowFn == nil {
		nowFn = time.Now
	}

	var b strings.Builder
	b.WriteString(nowFn().Format(time.RFC3339))
	b.WriteString(" [")
	b.WriteString(level)
	b.WriteString("] ")
	b.WriteString(msg)
	for i := 0; i+1 < len(kv); i += 2 {
		fmt.Fprintf(&b, " %v=%v", kv[i], kv[i+1])
	}
	b.WriteByte('\n')

	if err != nil {
		for _, line := range strings.Split(strings.TrimRight(err.Error(), "\n"), "\n") {
			b.WriteString("  ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}

	_, _ = io.WriteString(l.w, b.String())
}
