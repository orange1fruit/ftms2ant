//go:build securitylab && (darwin || linux)

package ble

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/orange1fruit/ftms2ant/internal/config"
)

func TestSecurityLabTracerArtifactsUseBroadPermissions(t *testing.T) {
	restoreUmask := syscall.Umask(0)
	defer syscall.Umask(restoreUmask)

	reportDir := filepath.Join(t.TempDir(), "reports")
	cfg := config.Default()
	cfg.ANT.Mode = "dry-run"
	cfg.Service.ReportDir = reportDir

	tracer, err := NewTracer(cfg, nil)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}
	defer func() {
		if err := tracer.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	}()

	tracer.Record(TraceEvent{Kind: "scan.start"})
	tracer.Record(TraceEvent{
		Kind:    "scan.result",
		Address: "c6:6c:08:fc:24:63",
		Name:    "FS-test",
		Fields:  map[string]any{"matched": true},
	})

	artifacts := tracer.Artifacts()
	assertSecurityLabPerm(t, reportDir, 0o755)
	assertSecurityLabPerm(t, artifacts.NDJSONPath, 0o666)
	assertSecurityLabPerm(t, artifacts.SummaryPath, 0o644)
}

func TestSecurityLabTracerEventFloodProducesGrowingTrace(t *testing.T) {
	restoreUmask := syscall.Umask(0)
	defer syscall.Umask(restoreUmask)

	reportDir := filepath.Join(t.TempDir(), "reports")
	cfg := config.Default()
	cfg.ANT.Mode = "dry-run"
	cfg.Service.ReportDir = reportDir

	tracer, err := NewTracer(cfg, nil)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}

	for i := 0; i < 512; i++ {
		tracer.Record(TraceEvent{
			Kind:        "rower.packet.raw",
			Address:     "c6:6c:08:fc:24:63",
			Name:        "FS-test",
			ServiceUUID: "1826",
			CharUUID:    "2ad1",
			Hex:         strings.Repeat("ab", 24),
		})
	}

	if err := tracer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	artifacts := tracer.Artifacts()
	info, err := os.Stat(artifacts.NDJSONPath)
	if err != nil {
		t.Fatalf("Stat(%q): %v", artifacts.NDJSONPath, err)
	}
	if info.Size() < 64*1024 {
		t.Fatalf("ndjson trace size = %d, want at least 65536 bytes after event flood", info.Size())
	}
}

func assertSecurityLabPerm(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat(%q): %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s permissions = %#o, want %#o", path, got, want)
	}
}
