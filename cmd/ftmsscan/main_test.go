package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"tinygo.org/x/bluetooth"
)

type fakeScanAdapter struct {
	enableErr error
	scanErr   error
}

func (f fakeScanAdapter) Enable() error {
	return f.enableErr
}

func (f fakeScanAdapter) Scan(func(*bluetooth.Adapter, bluetooth.ScanResult)) error {
	return f.scanErr
}

func TestRunReturnsEnableError(t *testing.T) {
	var stdout bytes.Buffer

	err := run(&stdout, fakeScanAdapter{enableErr: errors.New("adapter unavailable")})
	if err == nil {
		t.Fatal("expected enable error")
	}
	if !strings.Contains(err.Error(), "enable BLE stack") {
		t.Fatalf("error = %v, want enable context", err)
	}
}

func TestRunReturnsScanError(t *testing.T) {
	var stdout bytes.Buffer

	err := run(&stdout, fakeScanAdapter{scanErr: errors.New("scan failed")})
	if err == nil {
		t.Fatal("expected scan error")
	}
	if !strings.Contains(err.Error(), "start scan") {
		t.Fatalf("error = %v, want scan context", err)
	}
	if got := stdout.String(); !strings.Contains(got, "scanning for FTMS") {
		t.Fatalf("stdout = %q, want scanning banner", got)
	}
}
