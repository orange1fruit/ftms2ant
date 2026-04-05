package ble

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"tinygo.org/x/bluetooth"

	"github.com/orange1fruit/ftms2ant/internal/config"
	"github.com/orange1fruit/ftms2ant/internal/ftms"
	"github.com/orange1fruit/ftms2ant/internal/logx"
)

var (
	ftmsServiceUUID        = bluetooth.New16BitUUID(0x1826)
	ftmsFeatureUUID        = bluetooth.New16BitUUID(0x2ACC)
	ftmsControlPointUUID   = bluetooth.New16BitUUID(0x2AD9)
	ftmsRowerDataUUID      = bluetooth.New16BitUUID(0x2AD1)
	ftmsTrainingStatusUUID = bluetooth.New16BitUUID(0x2AD3)
	ftmsStatusUUID         = bluetooth.New16BitUUID(0x2ADA)
)

const (
	heartbeatGraceWindow  = 30 * time.Second
	autoStartInitialDelay = 3 * time.Second
	autoStartRetryDelay   = 15 * time.Second
)

type Streamer struct {
	cfg    config.Config
	logger *logx.Logger
	tracer Tracer
}

type StreamEvent struct {
	Kind string
	At   time.Time
}

const StreamEventDisconnected = "disconnected"

func NewStreamer(cfg config.Config, logger *logx.Logger, tracer Tracer) *Streamer {
	if tracer == nil {
		tracer = noopTracer{}
	}
	return &Streamer{cfg: cfg, logger: logger, tracer: tracer}
}

func (s *Streamer) Stream(ctx context.Context, updates chan<- ftms.Packet, events chan<- StreamEvent) error {
	adapter, err := newAdapter(s.cfg.BLE.Adapter)
	if err != nil {
		s.tracer.Record(TraceEvent{
			Kind: "adapter.enable.error",
			Err:  err.Error(),
		})
		return err
	}
	s.tracer.Record(TraceEvent{
		Kind:   "adapter.enable.start",
		Fields: map[string]any{"adapter": s.cfg.BLE.Adapter},
	})
	if err := adapter.Enable(); err != nil {
		s.tracer.Record(TraceEvent{
			Kind: "adapter.enable.error",
			Err:  err.Error(),
		})
		return fmt.Errorf("enable BLE adapter %s: %w", s.cfg.BLE.Adapter, err)
	}
	s.tracer.Record(TraceEvent{
		Kind:   "adapter.enable.ok",
		Fields: map[string]any{"adapter": s.cfg.BLE.Adapter},
	})
	defer s.tracer.Record(TraceEvent{Kind: "stream.end"})

	for attempt := 1; ; attempt++ {
		if ctx.Err() != nil {
			return nil
		}
		s.tracer.Record(TraceEvent{
			Kind:   "attempt.start",
			Fields: map[string]any{"attempt": attempt},
		})

		candidate, err := s.scan(ctx, adapter)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			s.tracer.Record(TraceEvent{
				Kind: "stream.error",
				Err:  err.Error(),
			})
			return err
		}

		s.logger.Infof("BLE connect %s (%s)", candidate.Name, candidate.Address.String())
		if err := s.streamDevice(ctx, adapter, candidate, updates); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			sendStreamEvent(events, StreamEvent{
				Kind: StreamEventDisconnected,
				At:   time.Now(),
			})
			s.logger.Warnf("BLE stream error: %v", err)
			s.tracer.Record(TraceEvent{
				Kind:    "stream.error",
				Address: candidate.Address.String(),
				Name:    candidate.Name,
				Err:     err.Error(),
			})
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(2 * time.Second):
			}
			continue
		}
	}
}

func sendStreamEvent(events chan<- StreamEvent, event StreamEvent) {
	if events == nil {
		return
	}
	select {
	case events <- event:
	default:
	}
}

type scanCandidate struct {
	Address        bluetooth.Address
	Name           string
	RSSI           int
	MatchReason    string
	HasFTMSService bool
}

func (s *Streamer) scan(ctx context.Context, adapter *bluetooth.Adapter) (scanCandidate, error) {
	resultCh := make(chan scanCandidate, 1)
	stopWatcher := make(chan struct{})

	s.tracer.Record(TraceEvent{Kind: "scan.start"})

	go func() {
		select {
		case <-ctx.Done():
			_ = adapter.StopScan()
		case <-stopWatcher:
		}
	}()
	defer close(stopWatcher)

	err := adapter.Scan(func(adapter *bluetooth.Adapter, result bluetooth.ScanResult) {
		rssi := int(result.RSSI)
		hasFTMSService := result.HasServiceUUID(ftmsServiceUUID)
		matched, matchReason := s.matchResult(result, hasFTMSService)
		s.tracer.Record(TraceEvent{
			Kind:           "scan.result",
			Address:        result.Address.String(),
			Name:           result.LocalName(),
			RSSI:           &rssi,
			MatchReason:    matchReason,
			HasFTMSService: boolPtr(hasFTMSService),
			Fields: map[string]any{
				"matched":       matched,
				"service_uuids": uuidStrings(result.ServiceUUIDs()),
			},
		})
		if !matched {
			return
		}
		candidate := scanCandidate{
			Address:        result.Address,
			Name:           result.LocalName(),
			RSSI:           rssi,
			MatchReason:    matchReason,
			HasFTMSService: hasFTMSService,
		}
		select {
		case resultCh <- candidate:
			_ = adapter.StopScan()
		default:
		}
	})
	if err != nil {
		s.tracer.Record(TraceEvent{
			Kind: "scan.stop",
			Err:  err.Error(),
		})
		return scanCandidate{}, fmt.Errorf("BLE scan failed: %w", err)
	}

	select {
	case <-ctx.Done():
		s.tracer.Record(TraceEvent{
			Kind:   "scan.stop",
			Fields: map[string]any{"reason": "context_done"},
		})
		return scanCandidate{}, ctx.Err()
	case candidate := <-resultCh:
		s.tracer.Record(TraceEvent{
			Kind:        "scan.stop",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			RSSI:        intPtr(candidate.RSSI),
			MatchReason: candidate.MatchReason,
			Fields: map[string]any{
				"reason":           "candidate_selected",
				"has_ftms_service": candidate.HasFTMSService,
			},
		})
		s.tracer.Record(TraceEvent{
			Kind:           "candidate.selected",
			Address:        candidate.Address.String(),
			Name:           candidate.Name,
			RSSI:           intPtr(candidate.RSSI),
			MatchReason:    candidate.MatchReason,
			HasFTMSService: boolPtr(candidate.HasFTMSService),
		})
		return candidate, nil
	}
}

func (s *Streamer) matchResult(result bluetooth.ScanResult, hasFTMSService bool) (bool, string) {
	if s.cfg.BLE.DeviceAddress != "" {
		if strings.EqualFold(result.Address.String(), s.cfg.BLE.DeviceAddress) {
			return true, "device_address"
		}
		return false, ""
	}
	if hasFTMSService {
		return true, "ftms_service"
	}

	name := strings.ToLower(result.LocalName())
	for _, prefix := range s.cfg.BLE.NamePrefixes {
		if strings.HasPrefix(name, strings.ToLower(prefix)) {
			return true, "name_prefix:" + prefix
		}
	}
	return false, ""
}

func (s *Streamer) streamDevice(ctx context.Context, adapter *bluetooth.Adapter, candidate scanCandidate, updates chan<- ftms.Packet) error {
	s.tracer.Record(TraceEvent{
		Kind:    "connect.start",
		Address: candidate.Address.String(),
		Name:    candidate.Name,
		RSSI:    intPtr(candidate.RSSI),
	})
	device, err := adapter.Connect(candidate.Address, bluetooth.ConnectionParams{})
	if err != nil {
		s.tracer.Record(TraceEvent{
			Kind:    "connect.error",
			Address: candidate.Address.String(),
			Name:    candidate.Name,
			Err:     err.Error(),
		})
		return fmt.Errorf("BLE connect %s: %w", candidate.Address.String(), err)
	}
	s.tracer.Record(TraceEvent{
		Kind:    "connect.ok",
		Address: candidate.Address.String(),
		Name:    candidate.Name,
		RSSI:    intPtr(candidate.RSSI),
	})
	defer func() {
		s.tracer.Record(TraceEvent{
			Kind:    "disconnect",
			Address: candidate.Address.String(),
			Name:    candidate.Name,
		})
		if err := device.Disconnect(); err != nil {
			s.logger.Warnf("BLE disconnect warning: %v", err)
		}
	}()

	s.tracer.Record(TraceEvent{
		Kind:    "service.discover.start",
		Address: candidate.Address.String(),
		Name:    candidate.Name,
	})
	services, err := device.DiscoverServices(nil)
	if err != nil {
		s.tracer.Record(TraceEvent{
			Kind:    "service.discover.error",
			Address: candidate.Address.String(),
			Name:    candidate.Name,
			Err:     err.Error(),
		})
		return fmt.Errorf("discover FTMS service: %w", err)
	}
	s.tracer.Record(TraceEvent{
		Kind:    "service.discover.ok",
		Address: candidate.Address.String(),
		Name:    candidate.Name,
		Fields: map[string]any{
			"uuids":            uuidStringsFromServices(services),
			"has_ftms_service": containsServiceUUID(services, ftmsServiceUUID),
		},
	})

	var ftmsService *bluetooth.DeviceService
	for i := range services {
		if services[i].UUID() == ftmsServiceUUID {
			ftmsService = &services[i]
			break
		}
	}
	if ftmsService == nil {
		return fmt.Errorf("FTMS service not found on %s", candidate.Address.String())
	}

	s.tracer.Record(TraceEvent{
		Kind:        "char.discover.start",
		Address:     candidate.Address.String(),
		Name:        candidate.Name,
		ServiceUUID: ftmsServiceUUID.String(),
	})
	chars, err := ftmsService.DiscoverCharacteristics(nil)
	if err != nil {
		s.tracer.Record(TraceEvent{
			Kind:        "char.discover.error",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			Err:         err.Error(),
		})
		return fmt.Errorf("discover FTMS characteristics: %w", err)
	}
	s.tracer.Record(TraceEvent{
		Kind:        "char.discover.ok",
		Address:     candidate.Address.String(),
		Name:        candidate.Name,
		ServiceUUID: ftmsServiceUUID.String(),
		Fields: map[string]any{
			"uuids": uuidStringsFromCharacteristics(chars),
		},
	})

	var featureChar, controlChar, rowerChar *bluetooth.DeviceCharacteristic
	var trainingChar, statusChar *bluetooth.DeviceCharacteristic
	for i := range chars {
		char := &chars[i]
		switch char.UUID() {
		case ftmsFeatureUUID:
			featureChar = char
		case ftmsControlPointUUID:
			controlChar = char
		case ftmsRowerDataUUID:
			rowerChar = char
		case ftmsTrainingStatusUUID:
			trainingChar = char
		case ftmsStatusUUID:
			statusChar = char
		}
	}
	if rowerChar == nil {
		return fmt.Errorf("FTMS rower data characteristic not found")
	}

	if featureChar != nil {
		s.tracer.Record(TraceEvent{
			Kind:        "feature.read.start",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsFeatureUUID.String(),
		})
		buf := make([]byte, 32)
		if n, err := featureChar.Read(buf); err == nil {
			payloadHex := hex.EncodeToString(buf[:n])
			s.logger.Debugf("FTMS feature=%s", payloadHex)
			s.tracer.Record(TraceEvent{
				Kind:        "feature.read.ok",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsFeatureUUID.String(),
				Hex:         payloadHex,
			})
		} else {
			s.logger.Warnf("FTMS feature read warning: %v", err)
			s.tracer.Record(TraceEvent{
				Kind:        "feature.read.error",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsFeatureUUID.String(),
				Err:         err.Error(),
			})
		}
	}

	if controlChar != nil {
		s.tracer.Record(TraceEvent{
			Kind:        "notify.enable.start",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsControlPointUUID.String(),
		})
		if err := controlChar.EnableNotifications(func(buf []byte) {
			payloadHex := hex.EncodeToString(buf)
			s.logger.Debugf("FTMS control-point=%s", payloadHex)
			s.tracer.Record(TraceEvent{
				Kind:        "cp.response",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsControlPointUUID.String(),
				Hex:         payloadHex,
			})
		}); err != nil {
			s.tracer.Record(TraceEvent{
				Kind:        "notify.enable.error",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsControlPointUUID.String(),
				Err:         err.Error(),
			})
			return fmt.Errorf("enable FTMS control-point notifications: %w", err)
		}
		s.tracer.Record(TraceEvent{
			Kind:        "notify.enable.ok",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsControlPointUUID.String(),
		})
	}
	if trainingChar != nil {
		s.tracer.Record(TraceEvent{
			Kind:        "notify.enable.start",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsTrainingStatusUUID.String(),
		})
		if err := trainingChar.EnableNotifications(func(buf []byte) {
			s.tracer.Record(TraceEvent{
				Kind:        "training.notification",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsTrainingStatusUUID.String(),
				Hex:         hex.EncodeToString(buf),
			})
		}); err != nil {
			s.tracer.Record(TraceEvent{
				Kind:        "notify.enable.error",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsTrainingStatusUUID.String(),
				Err:         err.Error(),
			})
			return fmt.Errorf("enable FTMS training-status notifications: %w", err)
		}
		s.tracer.Record(TraceEvent{
			Kind:        "notify.enable.ok",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsTrainingStatusUUID.String(),
		})
	}
	if statusChar != nil {
		s.tracer.Record(TraceEvent{
			Kind:        "notify.enable.start",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsStatusUUID.String(),
		})
		if err := statusChar.EnableNotifications(func(buf []byte) {
			s.tracer.Record(TraceEvent{
				Kind:        "status.notification",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsStatusUUID.String(),
				Hex:         hex.EncodeToString(buf),
			})
		}); err != nil {
			s.tracer.Record(TraceEvent{
				Kind:        "notify.enable.error",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsStatusUUID.String(),
				Err:         err.Error(),
			})
			return fmt.Errorf("enable FTMS status notifications: %w", err)
		}
		s.tracer.Record(TraceEvent{
			Kind:        "notify.enable.ok",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsStatusUUID.String(),
		})
	}

	packetCh := make(chan ftms.Packet, 32)
	s.tracer.Record(TraceEvent{
		Kind:        "notify.enable.start",
		Address:     candidate.Address.String(),
		Name:        candidate.Name,
		ServiceUUID: ftmsServiceUUID.String(),
		CharUUID:    ftmsRowerDataUUID.String(),
	})
	if err := rowerChar.EnableNotifications(func(buf []byte) {
		raw := append([]byte(nil), buf...)
		payloadHex := hex.EncodeToString(raw)
		s.tracer.Record(TraceEvent{
			Kind:        "rower.packet.raw",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsRowerDataUUID.String(),
			Hex:         payloadHex,
		})
		update, err := ftms.ParseRowerData(raw)
		if err != nil {
			s.logger.Warnf("FTMS parse warning: %v", err)
			s.tracer.Record(TraceEvent{
				Kind:        "parse.warn",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsRowerDataUUID.String(),
				Hex:         payloadHex,
				Err:         err.Error(),
			})
			return
		}
		s.tracer.Record(TraceEvent{
			Kind:        "rower.packet.parsed",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsRowerDataUUID.String(),
			Hex:         payloadHex,
			Fields:      rowerTraceFields(update),
		})
		packet := ftms.Packet{
			TimestampMicros: time.Now().UnixMicro(),
			Raw:             raw,
			Update:          update,
		}
		select {
		case packetCh <- packet:
		default:
			s.logger.Warnf("FTMS packet dropped: consumer backlog")
			s.tracer.Record(TraceEvent{
				Kind:        "packet.drop",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    ftmsRowerDataUUID.String(),
				Hex:         payloadHex,
				Err:         "consumer backlog",
			})
		}
	}); err != nil {
		s.tracer.Record(TraceEvent{
			Kind:        "notify.enable.error",
			Address:     candidate.Address.String(),
			Name:        candidate.Name,
			ServiceUUID: ftmsServiceUUID.String(),
			CharUUID:    ftmsRowerDataUUID.String(),
			Err:         err.Error(),
		})
		return fmt.Errorf("enable FTMS rower notifications: %w", err)
	}
	s.tracer.Record(TraceEvent{
		Kind:        "notify.enable.ok",
		Address:     candidate.Address.String(),
		Name:        candidate.Name,
		ServiceUUID: ftmsServiceUUID.String(),
		CharUUID:    ftmsRowerDataUUID.String(),
	})
	defer func() {
		if err := rowerChar.EnableNotifications(nil); err != nil {
			s.logger.Warnf("FTMS disable rower notifications warning: %v", err)
		}
	}()

	s.logger.Infof("FTMS rower notifications enabled")

	autoStartTimer := time.NewTimer(autoStartInitialDelay)
	defer autoStartTimer.Stop()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	probeChar := featureChar
	if probeChar == nil {
		probeChar = statusChar
	}
	if probeChar == nil {
		probeChar = rowerChar
	}

	gotMeaningfulPacket := false
	lastPacketAt := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return nil
		case packet := <-packetCh:
			if rowerUpdateHasUsableMetrics(packet.Update) {
				gotMeaningfulPacket = true
			}
			lastPacketAt = time.Now()
			select {
			case <-ctx.Done():
				return nil
			case updates <- packet:
			}
		case <-autoStartTimer.C:
			if !gotMeaningfulPacket && s.cfg.FTMS.AutoStartOnIdle && controlChar != nil {
				s.logger.Infof("FTMS only idle rower packets so far, sending request-control/start")
				writeMode := controlPointWriteMode()
				s.tracer.Record(TraceEvent{
					Kind:        "cp.write",
					Address:     candidate.Address.String(),
					Name:        candidate.Name,
					ServiceUUID: ftmsServiceUUID.String(),
					CharUUID:    ftmsControlPointUUID.String(),
					Hex:         "00",
					Fields:      map[string]any{"write_mode": writeMode},
				})
				if err := writeControlPoint(controlChar, []byte{0x00}); err != nil {
					s.tracer.Record(TraceEvent{
						Kind:        "cp.write.error",
						Address:     candidate.Address.String(),
						Name:        candidate.Name,
						ServiceUUID: ftmsServiceUUID.String(),
						CharUUID:    ftmsControlPointUUID.String(),
						Hex:         "00",
						Err:         err.Error(),
						Fields:      map[string]any{"write_mode": writeMode},
					})
				}
				time.Sleep(150 * time.Millisecond)
				s.tracer.Record(TraceEvent{
					Kind:        "cp.write",
					Address:     candidate.Address.String(),
					Name:        candidate.Name,
					ServiceUUID: ftmsServiceUUID.String(),
					CharUUID:    ftmsControlPointUUID.String(),
					Hex:         "07",
					Fields:      map[string]any{"write_mode": writeMode},
				})
				if err := writeControlPoint(controlChar, []byte{0x07}); err != nil {
					s.tracer.Record(TraceEvent{
						Kind:        "cp.write.error",
						Address:     candidate.Address.String(),
						Name:        candidate.Name,
						ServiceUUID: ftmsServiceUUID.String(),
						CharUUID:    ftmsControlPointUUID.String(),
						Hex:         "07",
						Err:         err.Error(),
						Fields:      map[string]any{"write_mode": writeMode},
					})
				}
				autoStartTimer.Reset(autoStartRetryDelay)
			}
		case <-heartbeat.C:
			if probeChar == nil {
				continue
			}
			buf := make([]byte, 32)
			s.tracer.Record(TraceEvent{
				Kind:        "heartbeat.read.start",
				Address:     candidate.Address.String(),
				Name:        candidate.Name,
				ServiceUUID: ftmsServiceUUID.String(),
				CharUUID:    probeChar.UUID().String(),
			})
			if n, err := probeChar.Read(buf); err != nil {
				now := time.Now()
				s.tracer.Record(TraceEvent{
					Kind:        "heartbeat.read.error",
					Address:     candidate.Address.String(),
					Name:        candidate.Name,
					ServiceUUID: ftmsServiceUUID.String(),
					CharUUID:    probeChar.UUID().String(),
					Err:         err.Error(),
				})
				if shouldIgnoreHeartbeatError(lastPacketAt, now) {
					s.logger.Warnf("BLE heartbeat probe failed after recent rower data, keeping stream alive: %v", err)
					continue
				}
				return fmt.Errorf("BLE heartbeat probe failed: %w", err)
			} else {
				s.tracer.Record(TraceEvent{
					Kind:        "heartbeat.read.ok",
					Address:     candidate.Address.String(),
					Name:        candidate.Name,
					ServiceUUID: ftmsServiceUUID.String(),
					CharUUID:    probeChar.UUID().String(),
					Hex:         hex.EncodeToString(buf[:n]),
				})
			}
		}
	}
}

func shouldIgnoreHeartbeatError(lastPacketAt, now time.Time) bool {
	if lastPacketAt.IsZero() {
		return false
	}
	return now.Sub(lastPacketAt) <= heartbeatGraceWindow
}

func rowerUpdateHasUsableMetrics(update ftms.RowerUpdate) bool {
	return positiveUint32(update.DistanceMeters) ||
		positiveUint16(update.StrokeCount) ||
		positiveUint8(update.StrokeRateSPM) ||
		nonZeroInt16(update.PowerWatts) ||
		positiveUint16(update.TotalCalories)
}

func rowerTraceFields(update ftms.RowerUpdate) map[string]any {
	fields := map[string]any{
		"flags": update.Flags,
	}
	setOptionalUint8Field(fields, "stroke_rate_spm", update.StrokeRateSPM)
	setOptionalUint16Field(fields, "stroke_count", update.StrokeCount)
	setOptionalUint8Field(fields, "avg_stroke_rate_spm", update.AverageStrokeRateSPM)
	setOptionalUint32Field(fields, "distance_m", update.DistanceMeters)
	setOptionalUint16Field(fields, "pace_seconds_per_500m", update.PaceSecondsPer500m)
	setOptionalUint16Field(fields, "avg_pace_seconds_per_500m", update.AveragePaceSecondsPer500m)
	setOptionalInt16Field(fields, "power_watts", update.PowerWatts)
	setOptionalInt16Field(fields, "avg_power_watts", update.AveragePowerWatts)
	setOptionalInt16Field(fields, "resistance_level", update.ResistanceLevel)
	setOptionalUint16Field(fields, "total_calories", update.TotalCalories)
	setOptionalUint16Field(fields, "energy_per_hour", update.EnergyPerHour)
	setOptionalUint8Field(fields, "energy_per_minute", update.EnergyPerMinute)
	setOptionalUint8Field(fields, "heart_rate_bpm", update.HeartRateBPM)
	setOptionalUint8Field(fields, "metabolic_equivalent", update.MetabolicEquivalent)
	setOptionalUint16Field(fields, "elapsed_seconds", update.ElapsedTimeSeconds)
	setOptionalUint16Field(fields, "remaining_seconds", update.RemainingTimeSeconds)
	return fields
}

func uuidStringsFromServices(services []bluetooth.DeviceService) []string {
	out := make([]string, 0, len(services))
	for _, service := range services {
		out = append(out, service.UUID().String())
	}
	return out
}

func containsServiceUUID(services []bluetooth.DeviceService, target bluetooth.UUID) bool {
	for _, service := range services {
		if service.UUID() == target {
			return true
		}
	}
	return false
}

func uuidStringsFromCharacteristics(chars []bluetooth.DeviceCharacteristic) []string {
	out := make([]string, 0, len(chars))
	for _, char := range chars {
		out = append(out, char.UUID().String())
	}
	return out
}

func uuidStrings(uuids []bluetooth.UUID) []string {
	out := make([]string, 0, len(uuids))
	for _, uuid := range uuids {
		out = append(out, uuid.String())
	}
	return out
}

func boolPtr(value bool) *bool {
	return &value
}

func intPtr(value int) *int {
	return &value
}

func positiveUint8(value *uint8) bool {
	return value != nil && *value > 0
}

func positiveUint16(value *uint16) bool {
	return value != nil && *value > 0
}

func positiveUint32(value *uint32) bool {
	return value != nil && *value > 0
}

func nonZeroInt16(value *int16) bool {
	return value != nil && *value != 0
}

func setOptionalUint8Field(fields map[string]any, key string, value *uint8) {
	if value != nil {
		fields[key] = *value
	}
}

func setOptionalUint16Field(fields map[string]any, key string, value *uint16) {
	if value != nil {
		fields[key] = *value
	}
}

func setOptionalUint32Field(fields map[string]any, key string, value *uint32) {
	if value != nil {
		fields[key] = *value
	}
}

func setOptionalInt16Field(fields map[string]any, key string, value *int16) {
	if value != nil {
		fields[key] = *value
	}
}
