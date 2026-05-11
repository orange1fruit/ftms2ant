//go:build securitylab

package ant

import (
	"bytes"
	"io"
	"log"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/logx"
)

func TestSecurityLabPageRequestFloodAmplifiesQueue(t *testing.T) {
	logger := newSecurityLabLogger(t, io.Discard, "info")
	scheduler := NewScheduler()
	sender := &ANTSender{
		logger:    logger,
		scheduler: scheduler,
	}

	request := securityLabPageRequest(pageFECapabilities, 0xFF)
	const requestCount = 8192

	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	started := time.Now()
	for i := 0; i < requestCount; i++ {
		sender.logTransportMessage(request, false)
	}
	elapsed := time.Since(started)

	var after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&after)

	got := securityLabQueueLen(scheduler)
	want := requestCount * 127
	if got != want {
		t.Fatalf("requested queue length = %d, want %d", got, want)
	}

	t.Logf(
		"queue_growth confirmed: requests=%d amplified_pages=%d approx_queue_bytes=%d heap_delta=%d elapsed=%s",
		requestCount,
		got,
		got,
		int64(after.Alloc)-int64(before.Alloc),
		elapsed,
	)
}

func TestSecurityLabPageRequestFloodAmplifiesLogs(t *testing.T) {
	var buf bytes.Buffer
	logger := newSecurityLabLogger(t, &buf, "info")
	scheduler := NewScheduler()
	sender := &ANTSender{
		logger:    logger,
		scheduler: scheduler,
	}

	request := securityLabPageRequest(pageManufacturerInfo, 0x84)
	const requestCount = 8

	for i := 0; i < requestCount; i++ {
		sender.logTransportMessage(request, false)
	}

	got := strings.Count(buf.String(), "ANT page request page=")
	if got != requestCount {
		t.Fatalf("request log line count = %d, want %d", got, requestCount)
	}
}

func TestSecurityLabWireFloodAmplifiesQueueThroughTransport(t *testing.T) {
	logger := newSecurityLabLogger(t, io.Discard, "info")
	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})

	transport := &Transport{
		port:   serverConn,
		logger: logger,
		rx:     make(chan Message, 32),
		errs:   make(chan error, 8),
		closed: make(chan struct{}),
	}
	scheduler := NewScheduler()
	sender := &ANTSender{
		transport: transport,
		logger:    logger,
		scheduler: scheduler,
	}

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		transport.readLoop()
	}()

	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		sender.monitorTransport()
	}()

	frame, err := EncodeMessage(msgAcknowledgedData, securityLabPageRequest(pageFECapabilities, 0xFF).Data)
	if err != nil {
		t.Fatalf("EncodeMessage: %v", err)
	}

	const frameCount = 1024
	for i := 0; i < frameCount; i++ {
		if _, err := clientConn.Write(frame); err != nil {
			t.Fatalf("write flood frame %d: %v", i, err)
		}
	}
	_ = clientConn.Close()

	want := frameCount * 127
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if securityLabQueueLen(scheduler) == want {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	got := securityLabQueueLen(scheduler)
	if got != want {
		t.Fatalf("requested queue length after wire flood = %d, want %d", got, want)
	}

	if err := transport.Close(); err != nil {
		t.Fatalf("transport.Close: %v", err)
	}

	select {
	case <-readDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for readLoop shutdown")
	}

	select {
	case <-monitorDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for monitorTransport shutdown")
	}
}

func securityLabPageRequest(page byte, count byte) Message {
	return Message{
		ID: msgAcknowledgedData,
		Data: []byte{
			defaultChannelNumber,
			pageRequestData,
			0xFF,
			0xFF,
			0xFF,
			0xFF,
			count,
			page,
			0x01,
		},
	}
}

func securityLabQueueLen(s *Scheduler) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requested)
}

func newSecurityLabLogger(t testing.TB, writer io.Writer, level string) *logx.Logger {
	t.Helper()
	logger, err := logx.New(log.New(writer, "", 0), level)
	if err != nil {
		t.Fatalf("logx.New: %v", err)
	}
	return logger
}
