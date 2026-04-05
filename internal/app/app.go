package app

import (
	"context"
	"fmt"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/ant"
	"github.com/orange1fruit/ftms2ant/internal/ble"
	"github.com/orange1fruit/ftms2ant/internal/config"
	"github.com/orange1fruit/ftms2ant/internal/ftms"
	"github.com/orange1fruit/ftms2ant/internal/logx"
	"github.com/orange1fruit/ftms2ant/internal/metrics"
)

func Run(ctx context.Context, cfg config.Config, logger *logx.Logger) error {
	tracker := metrics.NewTracker(time.Now)
	scheduler := ant.NewScheduler()
	sender, err := ant.NewSender(cfg.ANT, logger, scheduler)
	if err != nil {
		return err
	}
	defer func() {
		if err := sender.Close(); err != nil {
			logger.Warnf("ANT sender close failed: %v", err)
		}
	}()

	tracer, err := ble.NewTracer(cfg, logger)
	if err != nil {
		return err
	}
	defer func() {
		if err := tracer.Close(); err != nil {
			logger.Warnf("BLE trace close failed: %v", err)
		}
	}()

	reporter := newSessionReporter(logger, cfg.ANT.Mode == "dry-run", cfg.Service.ReportDir, newDebugArtifacts(tracer.Artifacts()))
	defer func() {
		reporter.Close(tracker.Snapshot())
	}()
	info := ant.DeviceInfo{
		DeviceNumber:    cfg.ANT.DeviceNumber,
		ManufacturerID:  cfg.ANT.ManufacturerID,
		ProductID:       cfg.ANT.ProductID,
		HardwareVersion: cfg.ANT.HardwareVersion,
		SoftwareVersion: cfg.ANT.SoftwareVersion,
	}

	broadcastErrCh := make(chan error, 1)
	go runBroadcaster(ctx, sender, tracker, scheduler, info, reporter, broadcastErrCh)

	updates := make(chan ftms.Packet, 64)
	streamEvents := make(chan ble.StreamEvent, 8)
	streamer := ble.NewStreamer(cfg, logger, tracer)
	streamErrCh := make(chan error, 1)
	go func() {
		streamErrCh <- streamer.Stream(ctx, updates, streamEvents)
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-broadcastErrCh:
			return err
		case err := <-streamErrCh:
			if err == nil || ctx.Err() != nil {
				return nil
			}
			return err
		case event := <-streamEvents:
			if event.Kind != ble.StreamEventDisconnected {
				continue
			}
			snapshot := tracker.MarkDisconnected(event.At)
			reporter.Observe(snapshot)
		case packet := <-updates:
			snapshot := tracker.Apply(time.UnixMicro(packet.TimestampMicros), packet.Update)
			reporter.Observe(snapshot)
		}
	}
}

func Replay(ctx context.Context, cfg config.Config, inputPath string, realtime bool, logger *logx.Logger) error {
	packets, err := ftms.LoadPacketsFromLog(inputPath)
	if err != nil {
		return err
	}

	tracker := metrics.NewTracker(nil)
	scheduler := ant.NewScheduler()
	sender, err := ant.NewSender(cfg.ANT, logger, scheduler)
	if err != nil {
		return err
	}
	defer func() {
		if err := sender.Close(); err != nil {
			logger.Warnf("ANT sender close failed: %v", err)
		}
	}()

	reporter := newSessionReporter(logger, cfg.ANT.Mode == "dry-run", cfg.Service.ReportDir, debugArtifacts{})
	defer func() {
		reporter.Close(tracker.Snapshot())
	}()
	info := ant.DeviceInfo{
		DeviceNumber:    cfg.ANT.DeviceNumber,
		ManufacturerID:  cfg.ANT.ManufacturerID,
		ProductID:       cfg.ANT.ProductID,
		HardwareVersion: cfg.ANT.HardwareVersion,
		SoftwareVersion: cfg.ANT.SoftwareVersion,
	}

	firstTime := time.UnixMicro(packets[0].TimestampMicros)
	nextTick := firstTime
	startWall := time.Now()

	sleepUntil := func(virtual time.Time) {
		if !realtime {
			return
		}
		target := startWall.Add(virtual.Sub(firstTime))
		if delay := time.Until(target); delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
			case <-timer.C:
			}
		}
	}

	for _, packet := range packets {
		packetTime := time.UnixMicro(packet.TimestampMicros)
		for !nextTick.After(packetTime) {
			sleepUntil(nextTick)
			snapshot := tracker.Advance(nextTick)
			reporter.Observe(snapshot)
			page := scheduler.Next(snapshot, info)
			if err := sender.SendPage(ctx, page); err != nil {
				return err
			}
			nextTick = nextTick.Add(250 * time.Millisecond)
		}

		sleepUntil(packetTime)
		snapshot := tracker.Apply(packetTime, packet.Update)
		reporter.Observe(snapshot)
	}

	for i := 0; i < 8; i++ {
		sleepUntil(nextTick)
		snapshot := tracker.Advance(nextTick)
		reporter.Observe(snapshot)
		page := scheduler.Next(snapshot, info)
		if err := sender.SendPage(ctx, page); err != nil {
			return err
		}
		nextTick = nextTick.Add(250 * time.Millisecond)
	}

	logger.Infof("replay complete: %d FTMS packets from %s", len(packets), inputPath)
	return nil
}

func runBroadcaster(ctx context.Context, sender ant.Sender, tracker *metrics.Tracker, scheduler *ant.Scheduler, info ant.DeviceInfo, reporter *sessionReporter, errCh chan<- error) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			snapshot := tracker.Advance(now)
			reporter.Observe(snapshot)
			page := scheduler.Next(snapshot, info)
			if err := sender.SendPage(ctx, page); err != nil {
				select {
				case errCh <- fmt.Errorf("broadcast page %d: %w", page[0], err):
				default:
				}
				return
			}
		}
	}
}
