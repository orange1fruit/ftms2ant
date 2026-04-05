package ble

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/config"
	"github.com/orange1fruit/ftms2ant/internal/logx"
)

type TraceArtifacts struct {
	NDJSONPath  string
	SummaryPath string
}

type TraceEvent struct {
	Kind           string         `json:"kind"`
	Address        string         `json:"address,omitempty"`
	Name           string         `json:"name,omitempty"`
	RSSI           *int           `json:"rssi,omitempty"`
	UUID           string         `json:"uuid,omitempty"`
	ServiceUUID    string         `json:"service_uuid,omitempty"`
	CharUUID       string         `json:"char_uuid,omitempty"`
	Hex            string         `json:"hex,omitempty"`
	MatchReason    string         `json:"match_reason,omitempty"`
	HasFTMSService *bool          `json:"has_ftms_service,omitempty"`
	Err            string         `json:"err,omitempty"`
	Fields         map[string]any `json:"fields,omitempty"`
}

type traceEnvelope struct {
	TS             string         `json:"ts"`
	Seq            uint64         `json:"seq"`
	RunID          string         `json:"run_id"`
	Kind           string         `json:"kind"`
	ElapsedMS      int64          `json:"elapsed_ms_from_run_start"`
	Address        string         `json:"address,omitempty"`
	Name           string         `json:"name,omitempty"`
	RSSI           *int           `json:"rssi,omitempty"`
	UUID           string         `json:"uuid,omitempty"`
	ServiceUUID    string         `json:"service_uuid,omitempty"`
	CharUUID       string         `json:"char_uuid,omitempty"`
	Hex            string         `json:"hex,omitempty"`
	MatchReason    string         `json:"match_reason,omitempty"`
	HasFTMSService *bool          `json:"has_ftms_service,omitempty"`
	Err            string         `json:"err,omitempty"`
	Fields         map[string]any `json:"fields,omitempty"`
}

type Tracer interface {
	Record(event TraceEvent)
	Artifacts() TraceArtifacts
	Close() error
}

type noopTracer struct{}

func (noopTracer) Record(TraceEvent)         {}
func (noopTracer) Artifacts() TraceArtifacts { return TraceArtifacts{} }
func (noopTracer) Close() error              { return nil }

type traceSummary struct {
	RunID                  string
	Adapter                string
	StartedAt              time.Time
	LastUpdatedAt          time.Time
	FinishedAt             time.Time
	FirstScanAt            time.Time
	CandidateSelectedAt    time.Time
	ConnectOKAt            time.Time
	FTMSServiceFoundAt     time.Time
	CharsFoundAt           time.Time
	NotifyCPAt             time.Time
	NotifyRowerAt          time.Time
	NotifyTrainingAt       time.Time
	NotifyStatusAt         time.Time
	Write00At              time.Time
	Response00At           time.Time
	Write07At              time.Time
	Response07At           time.Time
	FirstRowerAt           time.Time
	LastRowerAt            time.Time
	SelectedAddress        string
	SelectedName           string
	SelectedRSSI           *int
	SelectedMatchReason    string
	ServiceUUIDs           []string
	CharUUIDs              []string
	TotalScanEvents        int
	MatchedScanEvents      int
	ReconnectAttempts      int
	TotalRowerPackets      int
	MeaningfulRowerPackets int
	ControlPointResponses  int
	TrainingNotifications  int
	StatusNotifications    int
	ParseWarnings          int
	PacketDrops            int
	HeartbeatFailures      int
	LastError              string
}

type fileTracer struct {
	mu        sync.Mutex
	logger    *logx.Logger
	artifacts TraceArtifacts
	runID     string
	started   time.Time
	seq       uint64
	ndjson    *os.File
	writer    *bufio.Writer
	summary   traceSummary
	closed    bool
}

func NewTracer(cfg config.Config, logger *logx.Logger) (Tracer, error) {
	if strings.ToLower(cfg.ANT.Mode) != "dry-run" {
		return noopTracer{}, nil
	}
	if cfg.Service.ReportDir == "" {
		return noopTracer{}, nil
	}

	if err := os.MkdirAll(cfg.Service.ReportDir, 0o755); err != nil {
		return nil, fmt.Errorf("create BLE trace directory %s: %w", cfg.Service.ReportDir, err)
	}

	now := time.Now()
	runID := now.Format("20060102-150405")
	ndjsonPath, summaryPath := nextTracePaths(cfg.Service.ReportDir, runID)
	ndjsonFile, err := os.Create(ndjsonPath)
	if err != nil {
		return nil, fmt.Errorf("create BLE trace %s: %w", ndjsonPath, err)
	}

	t := &fileTracer{
		logger: logger,
		artifacts: TraceArtifacts{
			NDJSONPath:  ndjsonPath,
			SummaryPath: summaryPath,
		},
		runID:   runID,
		started: now,
		ndjson:  ndjsonFile,
		writer:  bufio.NewWriter(ndjsonFile),
		summary: traceSummary{
			RunID:     runID,
			Adapter:   cfg.BLE.Adapter,
			StartedAt: now,
		},
	}
	if err := t.writeSummaryLocked(); err != nil {
		_ = ndjsonFile.Close()
		return nil, err
	}
	return t, nil
}

func nextTracePaths(dir, runID string) (string, string) {
	base := filepath.Join(dir, "ble-trace-"+runID)
	ndjson := base + ".ndjson"
	summary := base + ".md"
	if _, err := os.Stat(ndjson); os.IsNotExist(err) {
		return ndjson, summary
	}
	for i := 1; ; i++ {
		ndjson = fmt.Sprintf("%s-%d.ndjson", base, i)
		summary = fmt.Sprintf("%s-%d.md", base, i)
		if _, err := os.Stat(ndjson); os.IsNotExist(err) {
			return ndjson, summary
		}
	}
}

func (t *fileTracer) Artifacts() TraceArtifacts {
	if t == nil {
		return TraceArtifacts{}
	}
	return t.artifacts
}

func (t *fileTracer) Record(event TraceEvent) {
	if t == nil || event.Kind == "" {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closed {
		return
	}

	now := time.Now()
	t.seq++
	envelope := traceEnvelope{
		TS:             now.Format(time.RFC3339Nano),
		Seq:            t.seq,
		RunID:          t.runID,
		Kind:           event.Kind,
		ElapsedMS:      now.Sub(t.started).Milliseconds(),
		Address:        event.Address,
		Name:           event.Name,
		RSSI:           event.RSSI,
		UUID:           event.UUID,
		ServiceUUID:    event.ServiceUUID,
		CharUUID:       event.CharUUID,
		Hex:            event.Hex,
		MatchReason:    event.MatchReason,
		HasFTMSService: event.HasFTMSService,
		Err:            event.Err,
		Fields:         event.Fields,
	}

	data, err := json.Marshal(envelope)
	if err != nil {
		t.warnf("BLE trace marshal failed: %v", err)
		return
	}
	if _, err := t.writer.Write(append(data, '\n')); err != nil {
		t.warnf("BLE trace write failed: %v", err)
		return
	}
	if err := t.writer.Flush(); err != nil {
		t.warnf("BLE trace flush failed: %v", err)
	}

	t.applySummary(now, event)
	if err := t.writeSummaryLocked(); err != nil {
		t.warnf("BLE trace summary write failed: %v", err)
	}
}

func (t *fileTracer) Close() error {
	if t == nil {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closed {
		return nil
	}
	t.closed = true
	t.summary.FinishedAt = time.Now()
	if err := t.writeSummaryLocked(); err != nil {
		t.warnf("BLE trace final summary write failed: %v", err)
	}
	if err := t.writer.Flush(); err != nil {
		t.warnf("BLE trace final flush failed: %v", err)
	}
	return t.ndjson.Close()
}

func (t *fileTracer) applySummary(now time.Time, event TraceEvent) {
	t.summary.LastUpdatedAt = now
	if event.Err != "" {
		t.summary.LastError = fmt.Sprintf("%s: %s", event.Kind, event.Err)
	}

	switch event.Kind {
	case "attempt.start":
		t.summary.ReconnectAttempts++
	case "scan.result":
		t.summary.TotalScanEvents++
		if t.summary.FirstScanAt.IsZero() {
			t.summary.FirstScanAt = now
		}
		if boolField(event.Fields, "matched") {
			t.summary.MatchedScanEvents++
		}
	case "candidate.selected":
		t.summary.CandidateSelectedAt = now
		t.summary.SelectedAddress = event.Address
		t.summary.SelectedName = event.Name
		t.summary.SelectedRSSI = event.RSSI
		t.summary.SelectedMatchReason = event.MatchReason
	case "connect.ok":
		t.summary.ConnectOKAt = now
	case "service.discover.ok":
		t.summary.ServiceUUIDs = stringListField(event.Fields, "uuids")
		if boolField(event.Fields, "has_ftms_service") {
			t.summary.FTMSServiceFoundAt = now
		}
	case "char.discover.ok":
		t.summary.CharsFoundAt = now
		t.summary.CharUUIDs = stringListField(event.Fields, "uuids")
	case "notify.enable.ok":
		switch event.CharUUID {
		case ftmsControlPointUUID.String():
			t.summary.NotifyCPAt = now
		case ftmsRowerDataUUID.String():
			t.summary.NotifyRowerAt = now
		case ftmsTrainingStatusUUID.String():
			t.summary.NotifyTrainingAt = now
		case ftmsStatusUUID.String():
			t.summary.NotifyStatusAt = now
		}
	case "cp.write":
		switch strings.ToLower(strings.TrimSpace(event.Hex)) {
		case "00":
			t.summary.Write00At = now
		case "07":
			t.summary.Write07At = now
		}
	case "cp.response":
		t.summary.ControlPointResponses++
		switch strings.ToLower(strings.TrimSpace(event.Hex)) {
		case "800001":
			t.summary.Response00At = now
		case "800701":
			t.summary.Response07At = now
		}
	case "training.notification":
		t.summary.TrainingNotifications++
	case "status.notification":
		t.summary.StatusNotifications++
	case "rower.packet.raw":
		t.summary.TotalRowerPackets++
		if t.summary.FirstRowerAt.IsZero() {
			t.summary.FirstRowerAt = now
		}
		t.summary.LastRowerAt = now
	case "rower.packet.parsed":
		if rowerTraceFieldsHaveUsableMetrics(event.Fields) {
			t.summary.MeaningfulRowerPackets++
		}
	case "parse.warn":
		t.summary.ParseWarnings++
	case "packet.drop":
		t.summary.PacketDrops++
	case "heartbeat.read.error":
		t.summary.HeartbeatFailures++
	}
}

func (t *fileTracer) writeSummaryLocked() error {
	if t == nil {
		return nil
	}
	content := t.summaryMarkdownLocked()
	return os.WriteFile(t.artifacts.SummaryPath, []byte(content), 0o644)
}

func (t *fileTracer) summaryMarkdownLocked() string {
	var b strings.Builder
	b.WriteString("# FTMS2ANT Dry-Run BLE Trace Summary\n\n")
	b.WriteString("- Run ID: `" + t.summary.RunID + "`\n")
	b.WriteString("- Adapter: `" + defaultString(t.summary.Adapter, "default") + "`\n")
	b.WriteString("- Started: `" + t.summary.StartedAt.Format(time.RFC3339) + "`\n")
	if !t.summary.FinishedAt.IsZero() {
		b.WriteString("- Finished: `" + t.summary.FinishedAt.Format(time.RFC3339) + "`\n")
	} else if !t.summary.LastUpdatedAt.IsZero() {
		b.WriteString("- Last updated: `" + t.summary.LastUpdatedAt.Format(time.RFC3339) + "`\n")
	}
	b.WriteString("- Verdict: `" + t.summary.verdict() + "`\n")
	b.WriteString("- NDJSON trace: `" + filepath.Base(t.artifacts.NDJSONPath) + "`\n")
	b.WriteString("\n")

	b.WriteString("## Counters\n\n")
	b.WriteString("| Metric | Value |\n")
	b.WriteString("| --- | --- |\n")
	fmt.Fprintf(&b, "| Scan events | %d |\n", t.summary.TotalScanEvents)
	fmt.Fprintf(&b, "| Matched scan events | %d |\n", t.summary.MatchedScanEvents)
	fmt.Fprintf(&b, "| Reconnect attempts | %d |\n", t.summary.ReconnectAttempts)
	fmt.Fprintf(&b, "| Control-point responses | %d |\n", t.summary.ControlPointResponses)
	fmt.Fprintf(&b, "| Rower packets | %d |\n", t.summary.TotalRowerPackets)
	fmt.Fprintf(&b, "| Meaningful rower packets | %d |\n", t.summary.MeaningfulRowerPackets)
	fmt.Fprintf(&b, "| Training notifications | %d |\n", t.summary.TrainingNotifications)
	fmt.Fprintf(&b, "| Status notifications | %d |\n", t.summary.StatusNotifications)
	fmt.Fprintf(&b, "| Parse warnings | %d |\n", t.summary.ParseWarnings)
	fmt.Fprintf(&b, "| Packet drops | %d |\n", t.summary.PacketDrops)
	fmt.Fprintf(&b, "| Heartbeat failures | %d |\n", t.summary.HeartbeatFailures)
	b.WriteString("\n")

	b.WriteString("## Selected Device\n\n")
	b.WriteString("- Address: `" + defaultString(t.summary.SelectedAddress, "n/a") + "`\n")
	b.WriteString("- Name: `" + defaultString(t.summary.SelectedName, "n/a") + "`\n")
	if t.summary.SelectedRSSI != nil {
		fmt.Fprintf(&b, "- RSSI: `%ddBm`\n", *t.summary.SelectedRSSI)
	}
	b.WriteString("- Match reason: `" + defaultString(t.summary.SelectedMatchReason, "n/a") + "`\n")
	if len(t.summary.ServiceUUIDs) > 0 {
		sort.Strings(t.summary.ServiceUUIDs)
		b.WriteString("- Services: `" + strings.Join(t.summary.ServiceUUIDs, ", ") + "`\n")
	}
	if len(t.summary.CharUUIDs) > 0 {
		sort.Strings(t.summary.CharUUIDs)
		b.WriteString("- Characteristics: `" + strings.Join(t.summary.CharUUIDs, ", ") + "`\n")
	}
	b.WriteString("\n")

	b.WriteString("## Timeline\n\n")
	b.WriteString("| Stage | At |\n")
	b.WriteString("| --- | --- |\n")
	for _, item := range []struct {
		Name string
		When time.Time
	}{
		{"first scan", t.summary.FirstScanAt},
		{"candidate selected", t.summary.CandidateSelectedAt},
		{"connect ok", t.summary.ConnectOKAt},
		{"ftms service found", t.summary.FTMSServiceFoundAt},
		{"chars found", t.summary.CharsFoundAt},
		{"notify cp", t.summary.NotifyCPAt},
		{"notify rower", t.summary.NotifyRowerAt},
		{"notify training", t.summary.NotifyTrainingAt},
		{"notify status", t.summary.NotifyStatusAt},
		{"cp write 00", t.summary.Write00At},
		{"cp rsp 800001", t.summary.Response00At},
		{"cp write 07", t.summary.Write07At},
		{"cp rsp 800701", t.summary.Response07At},
		{"first 2AD1", t.summary.FirstRowerAt},
		{"last 2AD1", t.summary.LastRowerAt},
	} {
		if item.When.IsZero() {
			b.WriteString("| " + item.Name + " | n/a |\n")
			continue
		}
		b.WriteString("| " + item.Name + " | `" + item.When.Format(time.RFC3339Nano) + "` |\n")
	}
	b.WriteString("\n")

	if t.summary.LastError != "" {
		b.WriteString("## Last Error\n\n")
		b.WriteString("`" + t.summary.LastError + "`\n")
	}

	return b.String()
}

func (s traceSummary) verdict() string {
	switch {
	case s.CandidateSelectedAt.IsZero():
		return "no device"
	case s.FTMSServiceFoundAt.IsZero():
		return "no ftms service"
	case s.TotalRowerPackets == 0 && s.Response00At.IsZero() && s.Response07At.IsZero():
		return "no cp response"
	case s.TotalRowerPackets == 0:
		return "no 2ad1"
	case s.MeaningfulRowerPackets == 0:
		return "idle-only 2ad1"
	default:
		if s.FirstRowerAt.IsZero() || s.LastRowerAt.IsZero() {
			return "partial 2ad1"
		}
		if s.TotalRowerPackets < 5 || s.LastRowerAt.Sub(s.FirstRowerAt) < 5*time.Second {
			return "partial 2ad1"
		}
		return "stable stream"
	}
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func stringListField(fields map[string]any, key string) []string {
	raw, ok := fields[key]
	if !ok {
		return nil
	}
	switch value := raw.(type) {
	case []string:
		return append([]string(nil), value...)
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func boolField(fields map[string]any, key string) bool {
	raw, ok := fields[key]
	if !ok {
		return false
	}
	value, ok := raw.(bool)
	return ok && value
}

func rowerTraceFieldsHaveUsableMetrics(fields map[string]any) bool {
	return positiveNumericField(fields, "distance_m") ||
		positiveNumericField(fields, "stroke_count") ||
		positiveNumericField(fields, "stroke_rate_spm") ||
		nonZeroNumericField(fields, "power_watts") ||
		positiveNumericField(fields, "total_calories")
}

func positiveNumericField(fields map[string]any, key string) bool {
	raw, ok := fields[key]
	if !ok {
		return false
	}
	switch value := raw.(type) {
	case int:
		return value > 0
	case int8:
		return value > 0
	case int16:
		return value > 0
	case int32:
		return value > 0
	case int64:
		return value > 0
	case uint:
		return value > 0
	case uint8:
		return value > 0
	case uint16:
		return value > 0
	case uint32:
		return value > 0
	case uint64:
		return value > 0
	case float32:
		return value > 0
	case float64:
		return value > 0
	default:
		return false
	}
}

func nonZeroNumericField(fields map[string]any, key string) bool {
	raw, ok := fields[key]
	if !ok {
		return false
	}
	switch value := raw.(type) {
	case int:
		return value != 0
	case int8:
		return value != 0
	case int16:
		return value != 0
	case int32:
		return value != 0
	case int64:
		return value != 0
	case uint:
		return value != 0
	case uint8:
		return value != 0
	case uint16:
		return value != 0
	case uint32:
		return value != 0
	case uint64:
		return value != 0
	case float32:
		return value != 0
	case float64:
		return value != 0
	default:
		return false
	}
}

func (t *fileTracer) warnf(format string, args ...any) {
	if t == nil || t.logger == nil {
		return
	}
	t.logger.Warnf(format, args...)
}
