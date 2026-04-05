package app

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/logx"
	"github.com/orange1fruit/ftms2ant/internal/metrics"
)

func TestSessionReporterLogsStartProgressAndFinish(t *testing.T) {
	var buf bytes.Buffer
	base := log.New(&buf, "", 0)
	logger, err := logx.New(base, "info")
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	reporter := newSessionReporter(logger, false, "", debugArtifacts{})
	now := time.Unix(1_700_000_000, 0)

	reporter.Observe(metrics.Snapshot{
		Timestamp:      now,
		State:          metrics.StateInUse,
		ElapsedSeconds: 5,
		DistanceMeters: 32,
		HasDistance:    true,
		StrokeRateSPM:  24,
		HasStrokeRate:  true,
		PowerWatts:     118,
		HasPower:       true,
	})
	reporter.Observe(metrics.Snapshot{
		Timestamp:      now.Add(12 * time.Second),
		State:          metrics.StateInUse,
		ElapsedSeconds: 17,
		DistanceMeters: 145,
		HasDistance:    true,
		StrokeRateSPM:  25,
		HasStrokeRate:  true,
		PowerWatts:     126,
		HasPower:       true,
	})
	reporter.Observe(metrics.Snapshot{
		Timestamp:      now.Add(16 * time.Second),
		State:          metrics.StateFinished,
		ElapsedSeconds: 17,
		DistanceMeters: 145,
		HasDistance:    true,
		StrokeRateSPM:  25,
		HasStrokeRate:  true,
		PowerWatts:     126,
		HasPower:       true,
	})

	output := buf.String()
	for _, expected := range []string{
		"[INFO] workout recording active:",
		"[INFO] workout recording:",
		"[INFO] workout finished:",
		"distance=145m",
		"power=126W",
	} {
		if !strings.Contains(output, expected) {
			t.Fatalf("missing %q in log output:\n%s", expected, output)
		}
	}
}

func TestSessionReporterWritesDryRunReport(t *testing.T) {
	var buf bytes.Buffer
	base := log.New(&buf, "", 0)
	logger, err := logx.New(base, "info")
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	reportDir := t.TempDir()
	reporter := newSessionReporter(logger, true, reportDir, debugArtifacts{
		BLETraceNDJSONPath:  filepath.Join(reportDir, "ble-trace-20260331-010203.ndjson"),
		BLETraceSummaryPath: filepath.Join(reportDir, "ble-trace-20260331-010203.md"),
	})
	now := time.Unix(1_700_000_000, 0)

	reporter.Observe(metrics.Snapshot{
		Timestamp:         now,
		State:             metrics.StateInUse,
		ElapsedSeconds:    1,
		DistanceMeters:    5,
		HasDistance:       true,
		StrokeRateSPM:     22,
		HasStrokeRate:     true,
		StrokeCount:       2,
		HasStrokeCount:    true,
		PaceSecondsPer500: 130,
		HasPace:           true,
		PowerWatts:        120,
		HasPower:          true,
		CaloriesKCal:      1,
		HasCalories:       true,
	})
	reporter.Observe(metrics.Snapshot{
		Timestamp:         now.Add(11 * time.Second),
		State:             metrics.StateInUse,
		ElapsedSeconds:    12,
		DistanceMeters:    105,
		HasDistance:       true,
		StrokeRateSPM:     26,
		HasStrokeRate:     true,
		StrokeCount:       20,
		HasStrokeCount:    true,
		PaceSecondsPer500: 125,
		HasPace:           true,
		PowerWatts:        140,
		HasPower:          true,
		CaloriesKCal:      8,
		HasCalories:       true,
	})
	reporter.Observe(metrics.Snapshot{
		Timestamp:         now.Add(14 * time.Second),
		State:             metrics.StateFinished,
		ElapsedSeconds:    12,
		DistanceMeters:    105,
		HasDistance:       true,
		StrokeRateSPM:     26,
		HasStrokeRate:     true,
		StrokeCount:       20,
		HasStrokeCount:    true,
		PaceSecondsPer500: 125,
		HasPace:           true,
		PowerWatts:        140,
		HasPower:          true,
		CaloriesKCal:      8,
		HasCalories:       true,
	})

	entries, err := os.ReadDir(reportDir)
	if err != nil {
		t.Fatalf("read report dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 report, got %d", len(entries))
	}

	content, err := os.ReadFile(filepath.Join(reportDir, entries[0].Name()))
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	text := string(content)
	for _, expected := range []string{
		"# FTMS2ANT Dry-Run Workout Report",
		"Status: `finished`",
		"| Distance | 105m |",
		"| Strokes | 20 |",
		"| Calories | 8kcal |",
		"| Avg power | 130W |",
		"| Best pace | 2:05/500m |",
		"## BLE Debug Artifacts",
		"BLE summary: `ble-trace-20260331-010203.md`",
		"BLE NDJSON: `ble-trace-20260331-010203.ndjson`",
		"| 0:01 | 5m | 22spm | 120W | 2:10/500m | 2 | 1kcal |",
		"| 0:12 | 105m | 26spm | 140W | 2:05/500m | 20 | 8kcal |",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("missing %q in report:\n%s", expected, text)
		}
	}
	if !strings.Contains(buf.String(), "dry-run workout report saved:") {
		t.Fatalf("expected report path in logs:\n%s", buf.String())
	}
}

func TestSessionReporterWritesInterruptedReportOnDisconnect(t *testing.T) {
	var buf bytes.Buffer
	base := log.New(&buf, "", 0)
	logger, err := logx.New(base, "info")
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	reportDir := t.TempDir()
	reporter := newSessionReporter(logger, true, reportDir, debugArtifacts{})
	now := time.Unix(1_700_000_100, 0)

	reporter.Observe(metrics.Snapshot{
		Timestamp:         now,
		Connected:         true,
		State:             metrics.StateInUse,
		ElapsedSeconds:    9,
		DistanceMeters:    72,
		HasDistance:       true,
		StrokeRateSPM:     24,
		HasStrokeRate:     true,
		StrokeCount:       11,
		HasStrokeCount:    true,
		PaceSecondsPer500: 128,
		HasPace:           true,
		PowerWatts:        134,
		HasPower:          true,
	})
	reporter.Observe(metrics.Snapshot{
		Timestamp: now.Add(2 * time.Second),
		State:     metrics.StateReady,
		Connected: false,
	})

	entries, err := os.ReadDir(reportDir)
	if err != nil {
		t.Fatalf("read report dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 report, got %d", len(entries))
	}

	content, err := os.ReadFile(filepath.Join(reportDir, entries[0].Name()))
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	text := string(content)
	for _, expected := range []string{
		"Status: `interrupted`",
		"| Distance | 72m |",
		"| Strokes | 11 |",
		"| Avg power | 134W |",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("missing %q in report:\n%s", expected, text)
		}
	}
	if !strings.Contains(buf.String(), "[INFO] workout interrupted:") {
		t.Fatalf("expected interrupted log in output:\n%s", buf.String())
	}
}
