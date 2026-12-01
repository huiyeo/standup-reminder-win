package logging_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"standup-reminder/internal/logging"
)

func TestLoggerWritesTimestampedEntriesAndCreatesDir(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "nested", "app.log")

	lg, err := logging.Open(logPath, 1024)
	if err != nil {
		t.Fatalf("Open(%q) failed: %v", logPath, err)
	}
	lg.Infof("started with sit=%d", 45)
	lg.Errorf("toast failed: %s", "timeout")
	if err := lg.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	content := string(raw)
	if !strings.Contains(content, "[INFO] started with sit=45\n") {
		t.Fatalf("missing INFO entry in log:\n%s", content)
	}
	if !strings.Contains(content, "[ERROR] toast failed: timeout\n") {
		t.Fatalf("missing ERROR entry in log:\n%s", content)
	}
}

func TestLoggerRotatesWhenExceedingMaxBytes(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "app.log")
	backupPath := logPath + ".1"

	lg, err := logging.Open(logPath, 120)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer lg.Close()

	for i := 0; i < 6; i++ {
		lg.Infof("entry-%d %s", i, strings.Repeat("x", 30))
	}

	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("expected rotated backup %q to exist: %v", backupPath, err)
	}
	curInfo, err := os.Stat(logPath)
	if err != nil {
		t.Fatalf("expected active log %q to exist: %v", logPath, err)
	}
	if curInfo.Size() == 0 {
		t.Fatalf("expected active log to contain post-rotation entries, got 0 bytes")
	}
}

func TestLoggerNilSafeAndConcurrentWrites(t *testing.T) {
	var nilLogger *logging.Logger
	nilLogger.Infof("should not panic")
	nilLogger.Errorf("should not panic")
	if err := nilLogger.Close(); err != nil {
		t.Fatalf("nil Close returned error: %v", err)
	}

	logPath := filepath.Join(t.TempDir(), "app.log")
	lg, err := logging.Open(logPath, 256)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	done := make(chan struct{}, 4)
	for g := 0; g < 4; g++ {
		go func(id int) {
			for i := 0; i < 10; i++ {
				lg.Infof("worker=%d iter=%d", id, i)
			}
			done <- struct{}{}
		}(g)
	}
	for g := 0; g < 4; g++ {
		<-done
	}
	if err := lg.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}

func TestDefaultLogPathMatchesConfigDir(t *testing.T) {
	cfgPath := filepath.Join("some", "dir", "config.json")
	want := filepath.Join("some", "dir", "app.log")
	if got := logging.DefaultLogPath(cfgPath); got != want {
		t.Fatalf("DefaultLogPath(%q) = %q, want %q", cfgPath, got, want)
	}
}

func TestLoggerWriteAfterCloseDoesNotReopen(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "app.log")
	backupPath := logPath + ".1"

	lg, err := logging.Open(logPath, 60)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	lg.Infof("before close %s", strings.Repeat("a", 20))
	if err := lg.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Writing a line that would exceed maxBytes must be a no-op after Close.
	lg.Infof("after close %s", strings.Repeat("b", 100))

	if _, err := os.Stat(backupPath); err == nil {
		t.Fatalf("expected no rotation after Close, but %q exists", backupPath)
	}
}
