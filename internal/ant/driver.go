package ant

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/config"
	"github.com/orange1fruit/ftms2ant/internal/logx"
)

type Sender interface {
	SendPage(context.Context, [8]byte) error
	Close() error
}

type DryRunSender struct {
	logger *logx.Logger
}

func NewDryRunSender(logger *logx.Logger) *DryRunSender {
	return &DryRunSender{logger: logger}
}

func (s *DryRunSender) SendPage(_ context.Context, page [8]byte) error {
	s.logger.Debugf("dry-run ANT page=%d payload=%s", page[0], hex.EncodeToString(page[:]))
	return nil
}

func (s *DryRunSender) Close() error {
	return nil
}

type ANTSender struct {
	transport *Transport
	logger    *logx.Logger
	scheduler *Scheduler
}

func NewSender(cfg config.ANTConfig, logger *logx.Logger, scheduler *Scheduler) (Sender, error) {
	if cfg.Mode == "dry-run" {
		logger.Infof("ANT sender running in dry-run mode")
		return NewDryRunSender(logger), nil
	}

	key, err := LoadNetworkKey(cfg.NetworkKeyFile)
	if err != nil {
		return nil, err
	}

	transport, err := OpenTransport(cfg.SerialPath, cfg.BaudRate, logger)
	if err != nil {
		return nil, err
	}

	sender := &ANTSender{
		transport: transport,
		logger:    logger,
		scheduler: scheduler,
	}

	if err := sender.init(context.Background(), cfg, key); err != nil {
		if closeErr := transport.Close(); closeErr != nil {
			logger.Warnf("ANT transport close failed after init error: %v", closeErr)
		}
		return nil, err
	}
	go sender.monitorTransport()
	return sender, nil
}

func (s *ANTSender) SendPage(_ context.Context, page [8]byte) error {
	s.logger.Debugf("ANT tx page=%d payload=%s", page[0], hex.EncodeToString(page[:]))
	payload := append([]byte{defaultChannelNumber}, page[:]...)
	return s.transport.Send(Message{
		ID:   msgBroadcastData,
		Data: payload,
	})
}

func (s *ANTSender) Close() error {
	return s.transport.Close()
}

func (s *ANTSender) init(ctx context.Context, cfg config.ANTConfig, key [8]byte) error {
	if err := s.transport.Send(Message{ID: msgSystemReset, Data: []byte{0x00}}); err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond)

	if err := s.sendExpect(ctx, msgTransmitPower, []byte{txPower0dBm}); err != nil {
		return err
	}
	if err := s.sendExpect(ctx, msgNetworkKey, append([]byte{defaultNetworkNumber}, key[:]...)); err != nil {
		return err
	}
	if err := s.sendExpect(ctx, msgAssignChannel, []byte{defaultChannelNumber, channelTypeMasterTransmit, defaultNetworkNumber}); err != nil {
		return err
	}
	channelID := []byte{
		defaultChannelNumber,
		byte(cfg.DeviceNumber),
		byte(cfg.DeviceNumber >> 8),
		deviceTypeFitnessEquipment,
		cfg.TransmissionType,
	}
	if err := s.sendExpect(ctx, msgSetChannelID, channelID); err != nil {
		return err
	}
	if err := s.sendExpect(ctx, msgChannelRFFreq, []byte{defaultChannelNumber, rfFrequencyAntPlus}); err != nil {
		return err
	}
	period := []byte{defaultChannelNumber, byte(defaultChannelPeriod & 0xFF), byte((defaultChannelPeriod >> 8) & 0xFF)}
	if err := s.sendExpect(ctx, msgChannelPeriod, period); err != nil {
		return err
	}
	if err := s.sendExpect(ctx, msgOpenChannel, []byte{defaultChannelNumber}); err != nil {
		return err
	}

	s.logger.Infof("ANT channel ready on %s", cfg.SerialPath)
	return nil
}

func (s *ANTSender) sendExpect(parent context.Context, commandID byte, data []byte) error {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()

	if err := s.transport.Send(Message{ID: commandID, Data: data}); err != nil {
		return err
	}

	_, err := s.transport.WaitFor(ctx, func(msg Message) bool {
		if msg.ID == msgStartupMessage && commandID == msgSystemReset {
			return true
		}
		if msg.ID != msgResponseEvent || len(msg.Data) < 3 {
			return false
		}
		if msg.Data[1] != commandID {
			return false
		}
		return msg.Data[2] == responseNoError
	})
	if err != nil {
		return fmt.Errorf("ANT command 0x%02X failed: %w", commandID, err)
	}
	return nil
}

func (s *ANTSender) monitorTransport() {
	incoming := s.transport.Incoming()
	errs := s.transport.Errors()
	sawTxEvent := false

	for incoming != nil || errs != nil {
		select {
		case msg, ok := <-incoming:
			if !ok {
				incoming = nil
				continue
			}
			if s.logTransportMessage(msg, sawTxEvent) {
				sawTxEvent = true
			}
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			s.logger.Warnf("ANT transport error: %v", err)
		}
	}
}

func (s *ANTSender) logTransportMessage(msg Message, sawTxEvent bool) bool {
	if request, ok := ParsePageRequest(msg); ok {
		queued := 0
		for i := 0; i < request.ResponseCount; i++ {
			if s.scheduler != nil && s.scheduler.QueuePage(request.Page) {
				queued++
			}
		}

		s.logger.Infof(
			"ANT page request page=%d count=%d ack=%t queued=%d",
			request.Page,
			request.ResponseCount,
			request.AckRequested,
			queued,
		)
		return sawTxEvent
	}

	switch msg.ID {
	case msgStartupMessage:
		s.logger.Debugf("ANT startup payload=%s", hex.EncodeToString(msg.Data))
		return sawTxEvent
	case msgResponseEvent:
		if len(msg.Data) < 3 {
			s.logger.Debugf("ANT response short payload=%s", hex.EncodeToString(msg.Data))
			return sawTxEvent
		}

		channel := msg.Data[0]
		target := msg.Data[1]
		code := msg.Data[2]
		if code == eventTx {
			if !sawTxEvent {
				s.logger.Infof("ANT transmit loop active on channel %d", channel)
				return true
			}
			return sawTxEvent
		}

		if code == responseNoError {
			s.logger.Debugf(
				"ANT response channel=%d target=%s code=%s",
				channel,
				antMessageName(target),
				antEventName(code),
			)
			return sawTxEvent
		}

		s.logger.Warnf(
			"ANT event channel=%d target=%s code=%s payload=%s",
			channel,
			antMessageName(target),
			antEventName(code),
			hex.EncodeToString(msg.Data),
		)
		return sawTxEvent
	default:
		s.logger.Debugf("ANT rx msg=%s payload=%s", antMessageName(msg.ID), hex.EncodeToString(msg.Data))
		return sawTxEvent
	}
}

func antMessageName(id byte) string {
	switch id {
	case msgResponseEvent:
		return "response_event"
	case msgAssignChannel:
		return "assign_channel"
	case msgChannelPeriod:
		return "channel_period"
	case msgChannelRFFreq:
		return "channel_rf_freq"
	case msgNetworkKey:
		return "network_key"
	case msgTransmitPower:
		return "transmit_power"
	case msgSystemReset:
		return "system_reset"
	case msgOpenChannel:
		return "open_channel"
	case msgBroadcastData:
		return "broadcast_data"
	case msgAcknowledgedData:
		return "acknowledged_data"
	case msgSetChannelID:
		return "set_channel_id"
	case msgStartupMessage:
		return "startup_message"
	default:
		return fmt.Sprintf("0x%02X", id)
	}
}

func antEventName(code byte) string {
	switch code {
	case responseNoError:
		return "no_error"
	case eventRxSearchTimeout:
		return "rx_search_timeout"
	case eventRxFail:
		return "rx_fail"
	case eventTx:
		return "tx"
	case eventTransferRxFailed:
		return "transfer_rx_failed"
	case eventTransferTxComplete:
		return "transfer_tx_completed"
	case eventTransferTxFailed:
		return "transfer_tx_failed"
	case eventChannelClosed:
		return "channel_closed"
	case eventRxFailGoToSearch:
		return "rx_fail_go_to_search"
	default:
		return fmt.Sprintf("0x%02X", code)
	}
}

func LoadNetworkKey(path string) ([8]byte, error) {
	var key [8]byte

	data, err := os.ReadFile(path)
	if err != nil {
		return key, fmt.Errorf("read ANT+ network key %s: %w", path, err)
	}

	builder := strings.Builder{}
	for _, r := range string(data) {
		switch {
		case r >= '0' && r <= '9':
			builder.WriteRune(r)
		case r >= 'a' && r <= 'f':
			builder.WriteRune(r)
		case r >= 'A' && r <= 'F':
			builder.WriteRune(r)
		}
	}

	raw := builder.String()
	if len(raw) != 16 {
		return key, fmt.Errorf("ANT+ network key must contain exactly 16 hex characters, got %d", len(raw))
	}

	decoded, err := hex.DecodeString(raw)
	if err != nil {
		return key, fmt.Errorf("decode ANT+ network key: %w", err)
	}
	copy(key[:], decoded)
	return key, nil
}
