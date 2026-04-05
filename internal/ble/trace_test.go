package ble

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/orange1fruit/ftms2ant/internal/config"
	"github.com/orange1fruit/ftms2ant/internal/ftms"
)

func TestFileTracerWritesArtifactsAndSummary(t *testing.T) {
	cfg := config.Default()
	cfg.ANT.Mode = "dry-run"
	cfg.Service.ReportDir = t.TempDir()

	tracer, err := NewTracer(cfg, nil)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}

	tracer.Record(TraceEvent{Kind: "attempt.start", Fields: map[string]any{"attempt": 1}})
	tracer.Record(TraceEvent{
		Kind:           "scan.result",
		Address:        "AA:BB:CC:DD:EE:FF",
		Name:           "FS-FC2463",
		RSSI:           intPtr(-54),
		MatchReason:    "ftms_service",
		HasFTMSService: boolPtr(true),
		Fields:         map[string]any{"matched": true},
	})
	tracer.Record(TraceEvent{
		Kind:           "candidate.selected",
		Address:        "AA:BB:CC:DD:EE:FF",
		Name:           "FS-FC2463",
		RSSI:           intPtr(-54),
		MatchReason:    "ftms_service",
		HasFTMSService: boolPtr(true),
	})
	tracer.Record(TraceEvent{
		Kind:   "service.discover.ok",
		Fields: map[string]any{"uuids": []string{ftmsServiceUUID.String()}, "has_ftms_service": true},
	})
	tracer.Record(TraceEvent{
		Kind:        "char.discover.ok",
		ServiceUUID: ftmsServiceUUID.String(),
		Fields: map[string]any{"uuids": []string{
			ftmsControlPointUUID.String(),
			ftmsRowerDataUUID.String(),
		}},
	})
	tracer.Record(TraceEvent{Kind: "notify.enable.ok", CharUUID: ftmsControlPointUUID.String()})
	tracer.Record(TraceEvent{Kind: "notify.enable.ok", CharUUID: ftmsRowerDataUUID.String()})
	tracer.Record(TraceEvent{Kind: "cp.write", Hex: "00"})
	tracer.Record(TraceEvent{Kind: "cp.response", Hex: "800001"})
	tracer.Record(TraceEvent{Kind: "cp.write", Hex: "07"})
	tracer.Record(TraceEvent{Kind: "cp.response", Hex: "800701"})
	tracer.Record(TraceEvent{Kind: "rower.packet.raw", Hex: "2c0b1c01000600005c0119000500ffffff000000"})
	tracer.Record(TraceEvent{
		Kind:   "rower.packet.parsed",
		Hex:    "2c0b1c01000600005c0119000500ffffff000000",
		Fields: map[string]any{"distance_m": 6, "stroke_rate_spm": 28, "power_watts": 25},
	})
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	artifacts := tracer.Artifacts()
	for _, path := range []string{artifacts.NDJSONPath, artifacts.SummaryPath} {
		if path == "" {
			t.Fatalf("artifact path is empty")
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("stat %s: %v", path, err)
		}
	}

	summary, err := os.ReadFile(artifacts.SummaryPath)
	if err != nil {
		t.Fatalf("read summary: %v", err)
	}
	text := string(summary)
	for _, expected := range []string{
		"# FTMS2ANT Dry-Run BLE Trace Summary",
		"Verdict: `partial 2ad1`",
		"| Rower packets | 1 |",
		"| Meaningful rower packets | 1 |",
		"| Control-point responses | 2 |",
		"FS-FC2463",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("missing %q in summary:\n%s", expected, text)
		}
	}

	lines, err := os.ReadFile(artifacts.NDJSONPath)
	if err != nil {
		t.Fatalf("read ndjson: %v", err)
	}
	records := strings.Split(strings.TrimSpace(string(lines)), "\n")
	if len(records) < 5 {
		t.Fatalf("expected multiple trace records, got %d", len(records))
	}
	for _, record := range records {
		var envelope map[string]any
		if err := json.Unmarshal([]byte(record), &envelope); err != nil {
			t.Fatalf("invalid ndjson record %q: %v", record, err)
		}
	}
}

func TestFileTracerCountsReplayFixturePackets(t *testing.T) {
	packets, err := ftms.LoadPacketsFromLog("../../testdata/ftms-replay.log")
	if err != nil {
		t.Fatalf("LoadPacketsFromLog: %v", err)
	}

	cfg := config.Default()
	cfg.ANT.Mode = "dry-run"
	cfg.Service.ReportDir = t.TempDir()

	tracer, err := NewTracer(cfg, nil)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}
	tracer.Record(TraceEvent{Kind: "candidate.selected", Address: "AA:BB:CC:DD:EE:FF"})
	tracer.Record(TraceEvent{
		Kind:   "service.discover.ok",
		Fields: map[string]any{"uuids": []string{ftmsServiceUUID.String()}, "has_ftms_service": true},
	})
	tracer.Record(TraceEvent{Kind: "cp.response", Hex: "800001"})
	tracer.Record(TraceEvent{Kind: "cp.response", Hex: "800701"})
	for _, packet := range packets {
		tracer.Record(TraceEvent{Kind: "rower.packet.raw", Hex: strings.ToLower(strings.TrimSpace(packetHex(packet.Raw)))})
		tracer.Record(TraceEvent{Kind: "rower.packet.parsed", Fields: rowerTraceFields(packet.Update)})
	}
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	summary, err := os.ReadFile(tracer.Artifacts().SummaryPath)
	if err != nil {
		t.Fatalf("read summary: %v", err)
	}
	text := string(summary)
	if !strings.Contains(text, "| Rower packets | 45 |") {
		t.Fatalf("expected replay packet count in summary:\n%s", text)
	}
	if !strings.Contains(text, "Verdict: `partial 2ad1`") {
		t.Fatalf("expected partial verdict for immediate replay events:\n%s", text)
	}
}

func TestFileTracerReportsNoFTMSService(t *testing.T) {
	cfg := config.Default()
	cfg.ANT.Mode = "dry-run"
	cfg.Service.ReportDir = t.TempDir()

	tracer, err := NewTracer(cfg, nil)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}
	tracer.Record(TraceEvent{
		Kind:    "candidate.selected",
		Address: "AA:BB:CC:DD:EE:FF",
		Name:    "Unknown",
	})
	tracer.Record(TraceEvent{
		Kind:   "service.discover.ok",
		Fields: map[string]any{"uuids": []string{"1800", "1801"}, "has_ftms_service": false},
	})
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	summary, err := os.ReadFile(tracer.Artifacts().SummaryPath)
	if err != nil {
		t.Fatalf("read summary: %v", err)
	}
	if !strings.Contains(string(summary), "Verdict: `no ftms service`") {
		t.Fatalf("expected no-ftms verdict:\n%s", string(summary))
	}
}

func TestFileTracerReportsIdleOnlyStream(t *testing.T) {
	cfg := config.Default()
	cfg.ANT.Mode = "dry-run"
	cfg.Service.ReportDir = t.TempDir()

	tracer, err := NewTracer(cfg, nil)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}
	tracer.Record(TraceEvent{
		Kind:    "candidate.selected",
		Address: "AA:BB:CC:DD:EE:FF",
		Name:    "FS-FC2463",
	})
	tracer.Record(TraceEvent{
		Kind:   "service.discover.ok",
		Fields: map[string]any{"uuids": []string{ftmsServiceUUID.String()}, "has_ftms_service": true},
	})
	tracer.Record(TraceEvent{Kind: "rower.packet.raw", Hex: "2c0b000000000000ffff00000000ffffff004200"})
	tracer.Record(TraceEvent{
		Kind:   "rower.packet.parsed",
		Hex:    "2c0b000000000000ffff00000000ffffff004200",
		Fields: map[string]any{"distance_m": 0, "elapsed_seconds": 66, "flags": 2860, "power_watts": 0, "stroke_count": 0, "stroke_rate_spm": 0, "total_calories": 0},
	})
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	summary, err := os.ReadFile(tracer.Artifacts().SummaryPath)
	if err != nil {
		t.Fatalf("read summary: %v", err)
	}
	text := string(summary)
	for _, expected := range []string{
		"Verdict: `idle-only 2ad1`",
		"| Rower packets | 1 |",
		"| Meaningful rower packets | 0 |",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("missing %q in summary:\n%s", expected, text)
		}
	}
}

func packetHex(raw []byte) string {
	const hexChars = "0123456789abcdef"
	if len(raw) == 0 {
		return ""
	}
	out := make([]byte, len(raw)*2)
	for i, b := range raw {
		out[i*2] = hexChars[b>>4]
		out[i*2+1] = hexChars[b&0x0f]
	}
	return string(out)
}
