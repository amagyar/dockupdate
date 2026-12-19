package logfile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDefaultPath(t *testing.T) {
	p := DefaultPath()
	if !strings.HasSuffix(p, filepath.Join("dockupdate.log")) {
		t.Fatalf("DefaultPath() = %q, want suffix dockupdate.log", p)
	}
}

func TestOpenCreatesDirAndAppends(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "dockupdate.log")

	l1, err := Open(path)
	if err != nil {
		t.Fatalf("Open(1) error = %v", err)
	}
	if l1.Path() != path {
		t.Fatalf("Path() = %q, want %q", l1.Path(), path)
	}
	l1.Info("first entry", "k", "v1")
	if err := l1.Close(); err != nil {
		t.Fatalf("Close(1) error = %v", err)
	}

	l2, err := Open(path)
	if err != nil {
		t.Fatalf("Open(2) error = %v", err)
	}
	l2.Error("second entry", errors.New("line one\nline two"), "container", "web")
	if err := l2.Close(); err != nil {
		t.Fatalf("Close(2) error = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile error = %v", err)
	}
	got := string(data)
	for _, want := range []string{
		"[INFO] first entry k=v1",
		"[ERROR] second entry container=web",
		"  line one\n",
		"  line two\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("log output missing %q:\n%s", want, got)
		}
	}
}

func TestFormatAndNilSafety(t *testing.T) {
	var nilLogger *Logger
	nilLogger.Info("ignored")
	nilLogger.Error("ignored", errors.New("boom"))
	if nilLogger.Path() != "" {
		t.Fatalf("nil Path() = %q, want empty", nilLogger.Path())
	}
	if err := nilLogger.Close(); err != nil {
		t.Fatalf("nil Close() = %v", err)
	}

	Nop().Info("also ignored")

	var buf bytes.Buffer
	l := New(&buf, "/tmp/test.log")
	l.now = func() time.Time { return time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC) }
	l.Error("update failed", errors.New("restart: compose up failed:\nport 80 in use"), "container", "nginx")

	want := "2026-12-19T10:00:00Z [ERROR] update failed container=nginx\n  restart: compose up failed:\n  port 80 in use\n"
	if buf.String() != want {
		t.Fatalf("got:\n%q\nwant:\n%q", buf.String(), want)
	}
}

func TestConcurrentWrites(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf, "")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			l.Info("event", "n", n)
		}(i)
	}
	wg.Wait()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 20 {
		t.Fatalf("got %d lines, want 20", len(lines))
	}
}
