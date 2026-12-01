package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const DefaultMaxBytes = 512 * 1024 // 512 KB per file (max ~1 MB with one backup)

// Logger writes timestamped lines to a single rotating log file.
// All methods are safe on a nil receiver and safe for concurrent use.
type Logger struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	file     *os.File
	size     int64
}

// DefaultLogPath places app.log alongside the given config path.
func DefaultLogPath(cfgPath string) string {
	return filepath.Join(filepath.Dir(cfgPath), "app.log")
}

// Open opens (or creates) a rotating log file at path.
func Open(path string, maxBytes int64) (*Logger, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	var size int64
	if fi, err := f.Stat(); err == nil {
		size = fi.Size()
	}
	return &Logger{
		path:     path,
		maxBytes: maxBytes,
		file:     f,
		size:     size,
	}, nil
}

// Infof writes an informational log line.
func (l *Logger) Infof(format string, args ...any) {
	l.write("INFO", format, args...)
}

// Errorf writes an error log line.
func (l *Logger) Errorf(format string, args ...any) {
	l.write("ERROR", format, args...)
}

// Close closes the underlying log file.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func (l *Logger) write(level, format string, args ...any) {
	if l == nil {
		return
	}
	line := fmt.Sprintf("%s [%s] %s\n", time.Now().Format("2006-01-02 15:04:05.000"), level, fmt.Sprintf(format, args...))

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return
	}
	if l.size > 0 && l.size+int64(len(line)) > l.maxBytes {
		l.rotateLocked()
	}
	if l.file == nil {
		return
	}
	n, _ := l.file.WriteString(line)
	l.size += int64(n)
}

func (l *Logger) rotateLocked() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	backup := l.path + ".1"
	_ = os.Remove(backup)
	if err := os.Rename(l.path, backup); err != nil {
		// On Windows, another process (e.g. an editor viewing app.log) may block rename.
		// Reopen in append mode rather than permanently dropping future logs.
		if f, openErr := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); openErr == nil {
			l.file = f
		}
		return
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	l.file = f
	l.size = 0
}
