package ant

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"
)

type failingReadWriteCloser struct {
	readCalls atomic.Int32
	readErr   error
}

func (f *failingReadWriteCloser) Read(_ []byte) (int, error) {
	f.readCalls.Add(1)
	return 0, f.readErr
}

func (f *failingReadWriteCloser) Write(p []byte) (int, error) {
	return len(p), nil
}

func (f *failingReadWriteCloser) Close() error {
	return nil
}

func TestTransportWaitForClosedErrorsChannelReturnsEOF(t *testing.T) {
	tport := &Transport{
		rx:   make(chan Message),
		errs: make(chan error),
	}
	close(tport.errs)

	_, err := tport.WaitFor(context.Background(), func(Message) bool { return true })
	if !errors.Is(err, io.EOF) {
		t.Fatalf("WaitFor() error = %v, want EOF", err)
	}
}

func TestTransportReadLoopStopsAfterReadError(t *testing.T) {
	port := &failingReadWriteCloser{readErr: io.EOF}
	tport := &Transport{
		port:   port,
		rx:     make(chan Message, 1),
		errs:   make(chan error, 1),
		closed: make(chan struct{}),
	}

	done := make(chan struct{})
	go func() {
		tport.readLoop()
		close(done)
	}()

	select {
	case err, ok := <-tport.errs:
		if !ok {
			t.Fatal("expected terminal read error before transport shutdown")
		}
		if !errors.Is(err, io.EOF) {
			t.Fatalf("readLoop() error = %v, want EOF", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for terminal read error")
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for readLoop to exit")
	}

	time.Sleep(20 * time.Millisecond)
	if got := port.readCalls.Load(); got != 1 {
		t.Fatalf("readLoop read count = %d, want 1", got)
	}
}
