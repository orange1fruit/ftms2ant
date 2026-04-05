package app

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/metrics"
)

type workoutSample struct {
	ElapsedSeconds uint16
	DistanceMeters uint32
	HasDistance    bool
	StrokeRateSPM  uint8
	HasStrokeRate  bool
	StrokeCount    uint16
	HasStrokeCount bool
	PaceSeconds    uint16
	HasPace        bool
	PowerWatts     int16
	HasPower       bool
	CaloriesKCal   uint16
	HasCalories    bool
}

type workoutSession struct {
	startedAt        time.Time
	lastSeenAt       time.Time
	lastSampleSecond uint16
	hasSample        bool
	samples          []workoutSample
	lastSnapshot     metrics.Snapshot
	strokeRateSum    uint64
	strokeRateCount  uint64
	maxStrokeRate    uint8
	powerSum         int64
	powerCount       uint64
	maxPower         int16
	paceSum          uint64
	paceCount        uint64
	bestPace         uint16
}

func newWorkoutSession(snapshot metrics.Snapshot) *workoutSession {
	session := &workoutSession{
		startedAt: snapshot.Timestamp,
		bestPace:  math.MaxUint16,
	}
	session.Observe(snapshot)
	return session
}

func (s *workoutSession) Observe(snapshot metrics.Snapshot) {
	if s.startedAt.IsZero() {
		s.startedAt = snapshot.Timestamp
	}
	if !snapshot.Timestamp.IsZero() {
		s.lastSeenAt = snapshot.Timestamp
	}
	s.lastSnapshot = snapshot

	if s.hasSample && snapshot.ElapsedSeconds == s.lastSampleSecond {
		return
	}

	sample := workoutSample{
		ElapsedSeconds: snapshot.ElapsedSeconds,
		DistanceMeters: snapshot.DistanceMeters,
		HasDistance:    snapshot.HasDistance,
		StrokeRateSPM:  snapshot.StrokeRateSPM,
		HasStrokeRate:  snapshot.HasStrokeRate,
		StrokeCount:    snapshot.StrokeCount,
		HasStrokeCount: snapshot.HasStrokeCount,
		PaceSeconds:    snapshot.PaceSecondsPer500,
		HasPace:        snapshot.HasPace,
		PowerWatts:     snapshot.PowerWatts,
		HasPower:       snapshot.HasPower,
		CaloriesKCal:   snapshot.CaloriesKCal,
		HasCalories:    snapshot.HasCalories,
	}
	s.samples = append(s.samples, sample)
	s.lastSampleSecond = snapshot.ElapsedSeconds
	s.hasSample = true
	s.updateStats(sample)
}

func (s *workoutSession) updateStats(sample workoutSample) {
	if sample.HasStrokeRate {
		s.strokeRateSum += uint64(sample.StrokeRateSPM)
		s.strokeRateCount++
		if sample.StrokeRateSPM > s.maxStrokeRate {
			s.maxStrokeRate = sample.StrokeRateSPM
		}
	}
	if sample.HasPower {
		s.powerSum += int64(sample.PowerWatts)
		s.powerCount++
		if sample.PowerWatts > s.maxPower {
			s.maxPower = sample.PowerWatts
		}
	}
	if sample.HasPace && sample.PaceSeconds > 0 {
		s.paceSum += uint64(sample.PaceSeconds)
		s.paceCount++
		if sample.PaceSeconds < s.bestPace {
			s.bestPace = sample.PaceSeconds
		}
	}
}

func (s *workoutSession) WriteMarkdown(dir, status string, artifacts debugArtifacts) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("report directory is empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create report directory %s: %w", dir, err)
	}

	filename := fmt.Sprintf("workout-%s.md", s.startedAt.Format("20060102-150405"))
	path := filepath.Join(dir, filename)
	for i := 1; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		path = filepath.Join(dir, fmt.Sprintf("workout-%s-%d.md", s.startedAt.Format("20060102-150405"), i))
	}

	content := s.markdown(status, artifacts)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("write report %s: %w", path, err)
	}
	return path, nil
}

func (s *workoutSession) markdown(status string, artifacts debugArtifacts) string {
	var b strings.Builder
	b.WriteString("# FTMS2ANT Dry-Run Workout Report\n\n")
	b.WriteString("- Status: `" + status + "`\n")
	b.WriteString("- Started: `" + s.startedAt.Format(time.RFC3339) + "`\n")
	if !s.lastSeenAt.IsZero() {
		b.WriteString("- Finished: `" + s.lastSeenAt.Format(time.RFC3339) + "`\n")
	}
	b.WriteString("- Observed duration: `" + formatDuration(s.duration()) + "`\n\n")

	b.WriteString("## Summary\n\n")
	b.WriteString("| Metric | Value |\n")
	b.WriteString("| --- | --- |\n")
	b.WriteString("| Distance | " + formatOptionalDistance(s.distanceTotal()) + " |\n")
	b.WriteString("| Strokes | " + formatOptionalUint(s.strokesTotal()) + " |\n")
	b.WriteString("| Calories | " + formatOptionalCalories(s.caloriesTotal()) + " |\n")
	b.WriteString("| Avg stroke rate | " + formatOptionalRounded(s.strokeRateAverage(), "spm") + " |\n")
	b.WriteString("| Max stroke rate | " + formatOptionalUint8Value(s.maxStrokeRateValue(), "spm") + " |\n")
	b.WriteString("| Avg power | " + formatOptionalRoundedSigned(s.powerAverage(), "W") + " |\n")
	b.WriteString("| Max power | " + formatOptionalInt16Value(s.maxPowerValue(), "W") + " |\n")
	b.WriteString("| Avg pace | " + formatOptionalPaceValue(s.paceAverage()) + " |\n")
	b.WriteString("| Best pace | " + formatOptionalUint16Pace(s.bestPaceValue()) + " |\n")
	b.WriteString("\n")

	if artifacts.BLETraceSummaryPath != "" || artifacts.BLETraceNDJSONPath != "" {
		b.WriteString("## BLE Debug Artifacts\n\n")
		if artifacts.BLETraceSummaryPath != "" {
			b.WriteString("- BLE summary: `" + filepath.Base(artifacts.BLETraceSummaryPath) + "`\n")
		}
		if artifacts.BLETraceNDJSONPath != "" {
			b.WriteString("- BLE NDJSON: `" + filepath.Base(artifacts.BLETraceNDJSONPath) + "`\n")
		}
		b.WriteString("\n")
	}

	if len(s.samples) > 0 {
		b.WriteString("## Samples\n\n")
		b.WriteString("| Elapsed | Distance | Stroke rate | Power | Pace | Strokes | Calories |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, sample := range s.samples {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n",
				formatElapsed(sample.ElapsedSeconds),
				formatOptionalDistance(optionalUint32(sample.HasDistance, sample.DistanceMeters)),
				formatOptionalUint8Value(optionalUint8(sample.HasStrokeRate, sample.StrokeRateSPM), "spm"),
				formatOptionalInt16Value(optionalInt16(sample.HasPower, sample.PowerWatts), "W"),
				formatOptionalUint16Pace(optionalUint16(sample.HasPace, sample.PaceSeconds)),
				formatOptionalUint(optionalUint(sample.HasStrokeCount, uint32(sample.StrokeCount))),
				formatOptionalCalories(optionalUint(sample.HasCalories, uint32(sample.CaloriesKCal))),
			)
		}
	}

	return b.String()
}

func (s *workoutSession) duration() time.Duration {
	if s.startedAt.IsZero() || s.lastSeenAt.IsZero() || s.lastSeenAt.Before(s.startedAt) {
		return 0
	}
	return s.lastSeenAt.Sub(s.startedAt)
}

func (s *workoutSession) distanceTotal() *uint32 {
	return optionalUint32(s.lastSnapshot.HasDistance, s.lastSnapshot.DistanceMeters)
}

func (s *workoutSession) strokesTotal() *uint32 {
	if !s.lastSnapshot.HasStrokeCount {
		return nil
	}
	value := uint32(s.lastSnapshot.StrokeCount)
	return &value
}

func (s *workoutSession) caloriesTotal() *uint32 {
	if !s.lastSnapshot.HasCalories {
		return nil
	}
	value := uint32(s.lastSnapshot.CaloriesKCal)
	return &value
}

func (s *workoutSession) strokeRateAverage() *float64 {
	if s.strokeRateCount == 0 {
		return nil
	}
	value := float64(s.strokeRateSum) / float64(s.strokeRateCount)
	return &value
}

func (s *workoutSession) powerAverage() *float64 {
	if s.powerCount == 0 {
		return nil
	}
	value := float64(s.powerSum) / float64(s.powerCount)
	return &value
}

func (s *workoutSession) paceAverage() *uint16 {
	if s.paceCount == 0 {
		return nil
	}
	value := uint16(math.Round(float64(s.paceSum) / float64(s.paceCount)))
	return &value
}

func (s *workoutSession) maxStrokeRateValue() *uint8 {
	if s.strokeRateCount == 0 {
		return nil
	}
	return &s.maxStrokeRate
}

func (s *workoutSession) maxPowerValue() *int16 {
	if s.powerCount == 0 {
		return nil
	}
	return &s.maxPower
}

func (s *workoutSession) bestPaceValue() *uint16 {
	if s.paceCount == 0 || s.bestPace == math.MaxUint16 {
		return nil
	}
	return &s.bestPace
}

func formatDuration(value time.Duration) string {
	seconds := uint16(math.Round(value.Seconds()))
	return formatMinSec(seconds)
}

func formatOptionalDistance(value *uint32) string {
	if value == nil {
		return "n/a"
	}
	return fmt.Sprintf("%dm", *value)
}

func formatOptionalCalories(value *uint32) string {
	if value == nil {
		return "n/a"
	}
	return fmt.Sprintf("%dkcal", *value)
}

func formatOptionalUint(value *uint32) string {
	if value == nil {
		return "n/a"
	}
	return fmt.Sprintf("%d", *value)
}

func formatOptionalRounded(value *float64, unit string) string {
	if value == nil {
		return "n/a"
	}
	return fmt.Sprintf("%d%s", int(math.Round(*value)), unit)
}

func formatOptionalRoundedSigned(value *float64, unit string) string {
	if value == nil {
		return "n/a"
	}
	return fmt.Sprintf("%d%s", int(math.Round(*value)), unit)
}

func formatOptionalPaceValue(value *uint16) string {
	return formatOptionalUint16Pace(value)
}

func formatOptionalUint8Value(value *uint8, unit string) string {
	if value == nil {
		return "n/a"
	}
	return fmt.Sprintf("%d%s", *value, unit)
}

func formatOptionalInt16Value(value *int16, unit string) string {
	if value == nil {
		return "n/a"
	}
	return fmt.Sprintf("%d%s", *value, unit)
}

func formatOptionalUint16Pace(value *uint16) string {
	if value == nil {
		return "n/a"
	}
	return formatPace(*value) + "/500m"
}

func optionalUint32(ok bool, value uint32) *uint32 {
	if !ok {
		return nil
	}
	return &value
}

func optionalUint(ok bool, value uint32) *uint32 {
	if !ok {
		return nil
	}
	return &value
}

func optionalUint8(ok bool, value uint8) *uint8 {
	if !ok {
		return nil
	}
	return &value
}

func optionalUint16(ok bool, value uint16) *uint16 {
	if !ok {
		return nil
	}
	return &value
}

func optionalInt16(ok bool, value int16) *int16 {
	if !ok {
		return nil
	}
	return &value
}
