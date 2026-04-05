package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadFileRejectsUnknownFields(t *testing.T) {
	path := writeTempConfig(t, "ble:\n  adapter: hci0\n  unexpected: true\n")

	_, err := LoadFile(path)
	if err == nil {
		t.Fatal("expected unknown field error")
	}
	if !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("error = %v, want reference to unknown field", err)
	}
}

func TestLoadFileRejectsInvalidDeviceAddress(t *testing.T) {
	path := writeTempConfig(t, "ble:\n  device_address: not-a-mac\n")

	_, err := LoadFile(path)
	if err == nil {
		t.Fatal("expected invalid device address error")
	}
	if !strings.Contains(err.Error(), "ble.device_address") {
		t.Fatalf("error = %v, want ble.device_address validation failure", err)
	}
}

func TestLoadFileCanonicalizesDeviceAddress(t *testing.T) {
	path := writeTempConfig(t, "ble:\n  device_address: AA-BB-CC-DD-EE-FF\n")

	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if cfg.BLE.DeviceAddress != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("device_address = %q, want canonical lower-case form", cfg.BLE.DeviceAddress)
	}
}

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q): %v", path, err)
	}
	return path
}
