package ant

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"sync"

	serial "go.bug.st/serial"

	"github.com/orange1fruit/ftms2ant/internal/logx"
)

type Transport struct {
	port   io.ReadWriteCloser
	logger *logx.Logger

	mu     sync.Mutex
	rx     chan Message
	errs   chan error
	closed chan struct{}
}

func OpenTransport(path string, baudRate int, logger *logx.Logger) (*Transport, error) {
	mode := &serial.Mode{
		BaudRate: baudRate,
	}
	port, err := serial.Open(path, mode)
	if err != nil {
		return nil, fmt.Errorf("open ANT serial %s: %w", path, err)
	}

	t := &Transport{
		port:   port,
		logger: logger,
		rx:     make(chan Message, 32),
		errs:   make(chan error, 8),
		closed: make(chan struct{}),
	}
	go t.readLoop()
	return t, nil
}

func (t *Transport) Incoming() <-chan Message {
	return t.rx
}

func (t *Transport) Errors() <-chan error {
	return t.errs
}

func (t *Transport) Send(msg Message) error {
	frame, err := EncodeMessage(msg.ID, msg.Data)
	if err != nil {
		return err
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	_, err = t.port.Write(frame)
	if err != nil {
		return fmt.Errorf("write ANT frame 0x%02X: %w", msg.ID, err)
	}
	return nil
}

func (t *Transport) WaitFor(ctx context.Context, fn func(Message) bool) (Message, error) {
	for {
		select {
		case <-ctx.Done():
			return Message{}, ctx.Err()
		case err := <-t.errs:
			return Message{}, err
		case msg, ok := <-t.rx:
			if !ok {
				return Message{}, io.EOF
			}
			if fn(msg) {
				return msg, nil
			}
		}
	}
}

func (t *Transport) Close() error {
	select {
	case <-t.closed:
		return nil
	default:
		close(t.closed)
	}
	return t.port.Close()
}

func (t *Transport) readLoop() {
	reader := bufio.NewReader(t.port)
	for {
		select {
		case <-t.closed:
			close(t.rx)
			close(t.errs)
			return
		default:
		}

		frame, err := readFrame(reader)
		if err != nil {
			select {
			case <-t.closed:
				close(t.rx)
				close(t.errs)
				return
			case t.errs <- err:
			default:
			}
			continue
		}

		msg, err := DecodeMessage(frame)
		if err != nil {
			select {
			case t.errs <- err:
			default:
			}
			continue
		}
		select {
		case <-t.closed:
			close(t.rx)
			close(t.errs)
			return
		case t.rx <- msg:
		}
	}
}

func readFrame(reader *bufio.Reader) ([]byte, error) {
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return nil, err
		}
		if b != syncByte {
			continue
		}

		length, err := reader.ReadByte()
		if err != nil {
			return nil, err
		}
		frame := make([]byte, int(length)+4)
		frame[0] = b
		frame[1] = length

		if _, err := io.ReadFull(reader, frame[2:]); err != nil {
			return nil, err
		}
		return frame, nil
	}
}
