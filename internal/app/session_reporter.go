package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/ble"
	"github.com/orange1fruit/ftms2ant/internal/logx"
	"github.com/orange1fruit/ftms2ant/internal/metrics"
)

type debugArtifacts struct {
	BLETraceNDJSONPath  string
	BLETraceSummaryPath string
}

func newDebugArtifacts(trace ble.TraceArtifacts) debugArtifacts {
	return debugArtifacts{
		BLETraceNDJSONPath:  trace.NDJSONPath,
		BLETraceSummaryPath: trace.SummaryPath,
	}
}

type sessionReporter struct {
	logger       *logx.Logger
	reportDir    string
	writeReports bool
	artifacts    debugArtifacts
	session      *workoutSession

	active            bool
	finished          bool
	lastProgressAt    time.Time
	lastDistanceMeter uint32
	lastElapsedSec    uint16
}

func newSessionReporter(logger *logx.Logger, writeReports bool, reportDir string, artifacts debugArtifacts) *sessionReporter {
	return &sessionReporter{
		logger:       logger,
		writeReports: writeReports,
		reportDir:    reportDir,
		artifacts:    artifacts,
	}
}

func (r *sessionReporter) Observe(snapshot metrics.Snapshot) {
	switch snapshot.State {
	case metrics.StateInUse:
		if !r.active {
			r.active = true
			r.finished = false
			r.session = newWorkoutSession(snapshot)
			r.logProgress("workout recording active", snapshot)
			return
		}
		if r.session != nil {
			r.session.Observe(snapshot)
		}
		if r.shouldLogProgress(snapshot) {
			r.logProgress("workout recording", snapshot)
		}
	case metrics.StateFinished:
		if r.active {
			r.active = false
			r.finished = true
			if r.session != nil {
				r.session.Observe(snapshot)
			}
			r.logProgress("workout finished", snapshot)
			r.persistReport("finished")
		}
	case metrics.StateReady:
		if !snapshot.Connected && r.active && r.session != nil {
			r.active = false
			r.finished = true
			r.logProgress("workout interrupted", r.session.lastSnapshot)
			r.persistReport("interrupted")
		}
		r.active = false
		r.finished = false
		if !r.active {
			r.session = nil
		}
	}
}

func (r *sessionReporter) Close(snapshot metrics.Snapshot) {
	if !r.active || r.session == nil {
		return
	}
	r.session.Observe(snapshot)
	r.logProgress("workout interrupted", snapshot)
	r.persistReport("interrupted")
	r.active = false
	r.finished = true
}

func (r *sessionReporter) shouldLogProgress(snapshot metrics.Snapshot) bool {
	if r.lastProgressAt.IsZero() {
		return true
	}
	if snapshot.HasDistance && snapshot.DistanceMeters >= r.lastDistanceMeter+100 {
		return true
	}
	if snapshot.ElapsedSeconds >= r.lastElapsedSec+10 {
		return true
	}
	return false
}

func (r *sessionReporter) logProgress(message string, snapshot metrics.Snapshot) {
	r.lastProgressAt = snapshot.Timestamp
	r.lastDistanceMeter = snapshot.DistanceMeters
	r.lastElapsedSec = snapshot.ElapsedSeconds
	r.logger.Infof("%s: %s", message, formatSnapshot(snapshot))
}

func (r *sessionReporter) persistReport(status string) {
	if !r.writeReports || r.session == nil {
		return
	}
	path, err := r.session.WriteMarkdown(r.reportDir, status, r.artifacts)
	if err != nil {
		r.logger.Warnf("dry-run workout report write failed: %v", err)
		return
	}
	r.logger.Infof("dry-run workout report saved: %s", path)
	r.session = nil
}

func formatSnapshot(snapshot metrics.Snapshot) string {
	parts := []string{
		fmt.Sprintf("elapsed=%s", formatElapsed(snapshot.ElapsedSeconds)),
	}

	if snapshot.HasDistance {
		parts = append(parts, fmt.Sprintf("distance=%dm", snapshot.DistanceMeters))
	}
	if snapshot.HasStrokeRate {
		parts = append(parts, fmt.Sprintf("stroke_rate=%dspm", snapshot.StrokeRateSPM))
	}
	if snapshot.HasPower {
		parts = append(parts, fmt.Sprintf("power=%dW", snapshot.PowerWatts))
	}
	if snapshot.HasPace {
		parts = append(parts, fmt.Sprintf("pace=%s/500m", formatPace(snapshot.PaceSecondsPer500)))
	}
	if snapshot.HasStrokeCount {
		parts = append(parts, fmt.Sprintf("strokes=%d", snapshot.StrokeCount))
	}
	if snapshot.HasCalories {
		parts = append(parts, fmt.Sprintf("calories=%dkcal", snapshot.CaloriesKCal))
	}

	return strings.Join(parts, " ")
}

func formatElapsed(seconds uint16) string {
	return formatMinSec(seconds)
}

func formatPace(seconds uint16) string {
	return formatMinSec(seconds)
}

func formatMinSec(seconds uint16) string {
	minutes := seconds / 60
	remaining := seconds % 60
	return fmt.Sprintf("%d:%02d", minutes, remaining)
}
