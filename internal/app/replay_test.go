package app

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/orange1fruit/ftms2ant/internal/config"
	"github.com/orange1fruit/ftms2ant/internal/logx"
)

func TestReplayWritesDryRunReport(t *testing.T) {
	t.Parallel()

	reportDir := t.TempDir()
	cfg := config.Default()
	cfg.ANT.Mode = "dry-run"
	cfg.Service.ReportDir = reportDir

	logger, err := logx.New(log.New(io.Discard, "", 0), "debug")
	if err != nil {
		t.Fatalf("logx.New: %v", err)
	}

	if err := Replay(context.Background(), cfg, filepath.Join("..", "..", "testdata", "ftms-replay.log"), false, logger); err != nil {
		t.Fatalf("Replay: %v", err)
	}

	matches, err := filepath.Glob(filepath.Join(reportDir, "workout-*.md"))
	if err != nil {
		t.Fatalf("Glob: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("len(matches) = %d, want 1", len(matches))
	}

	report, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", matches[0], err)
	}
	if len(report) == 0 {
		t.Fatalf("expected non-empty report")
	}
}
