package ant

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadNetworkKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ant.key")
	if err := os.WriteFile(path, []byte("B9 A5 21 FB BD 72 C3 45\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	key, err := LoadNetworkKey(path)
	if err != nil {
		t.Fatalf("LoadNetworkKey: %v", err)
	}

	want := [8]byte{0xB9, 0xA5, 0x21, 0xFB, 0xBD, 0x72, 0xC3, 0x45}
	if key != want {
		t.Fatalf("key = % X, want % X", key, want)
	}
}

func TestLoadNetworkKeyRejectsInvalidLength(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.key")
	if err := os.WriteFile(path, []byte("1234"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if _, err := LoadNetworkKey(path); err == nil {
		t.Fatalf("expected invalid key length error")
	}
}
