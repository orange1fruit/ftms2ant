package main

import (
	"fmt"
	"io"
	"os"

	"tinygo.org/x/bluetooth"
)

type scanAdapter interface {
	Enable() error
	Scan(func(*bluetooth.Adapter, bluetooth.ScanResult)) error
}

var (
	adapter         scanAdapter = bluetooth.DefaultAdapter
	ftmsServiceUUID             = bluetooth.New16BitUUID(0x1826)
)

func main() {
	if err := run(os.Stdout, adapter); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "ftmsscan: %v\n", err)
		os.Exit(1)
	}
}

func run(stdout io.Writer, adapter scanAdapter) error {
	if err := adapter.Enable(); err != nil {
		return fmt.Errorf("enable BLE stack: %w", err)
	}
	if _, err := fmt.Fprintln(stdout, "scanning for FTMS..."); err != nil {
		return err
	}
	if err := adapter.Scan(func(_ *bluetooth.Adapter, result bluetooth.ScanResult) {
		if result.HasServiceUUID(ftmsServiceUUID) {
			_, _ = fmt.Fprintf(stdout, "FTMS device: %s rssi=%d name=%q\n", result.Address.String(), result.RSSI, result.LocalName())
		}
	}); err != nil {
		return fmt.Errorf("start scan: %w", err)
	}
	return nil
}
