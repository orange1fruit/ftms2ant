//go:build securitylab && (darwin || linux)

package app

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/metrics"
)

func TestSecurityLabWorkoutReportUsesBroadPermissions(t *testing.T) {
	restoreUmask := syscall.Umask(0)
	defer syscall.Umask(restoreUmask)

	reportDir := filepath.Join(t.TempDir(), "reports")
	snapshot := metrics.Snapshot{
		Timestamp:         time.Unix(1_700_000_000, 0).UTC(),
		Connected:         true,
		State:             metrics.StateInUse,
		ElapsedSeconds:    42,
		DistanceMeters:    350,
		HasDistance:       true,
		StrokeRateSPM:     28,
		HasStrokeRate:     true,
		StrokeCount:       24,
		HasStrokeCount:    true,
		PaceSecondsPer500: 150,
		HasPace:           true,
		PowerWatts:        123,
		HasPower:          true,
		CaloriesKCal:      8,
		HasCalories:       true,
	}

	session := newWorkoutSession(snapshot)
	path, err := session.WriteMarkdown(reportDir, "finished", debugArtifacts{})
	if err != nil {
		t.Fatalf("WriteMarkdown: %v", err)
	}

	assertSecurityLabReportPerm(t, reportDir, 0o755)
	assertSecurityLabReportPerm(t, path, 0o644)
}

func assertSecurityLabReportPerm(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat(%q): %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s permissions = %#o, want %#o", path, got, want)
	}
}
