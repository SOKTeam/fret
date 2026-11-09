package secret

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreateIsStable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "secret.key")
	a, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("key file permissions: %v", info.Mode().Perm())
	}

	sealed, err := a.Seal([]byte("api-key-alldebrid"))
	if err != nil {
		t.Fatal(err)
	}
	// A restart reads the same key back and can decrypt.
	b, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := b.Open(sealed)
	if err != nil || !bytes.Equal(plain, []byte("api-key-alldebrid")) {
		t.Fatalf("Open = %q, %v", plain, err)
	}
}

func TestTamperingDetected(t *testing.T) {
	box, err := New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := box.Seal([]byte("secret"))
	sealed[len(sealed)-1] ^= 1
	if _, err := box.Open(sealed); err == nil {
		t.Error("tampered message accepted")
	}
	if _, err := box.Open([]byte{1, 2}); err == nil {
		t.Error("truncated message accepted")
	}
}

func TestBadKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.key")
	if err := os.WriteFile(path, []byte("too short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(path); err == nil {
		t.Error("key of the wrong size accepted")
	}
}
