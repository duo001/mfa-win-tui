package qrdecode

import (
	"os"
	"path/filepath"
	"testing"

	"rsc.io/qr"
)

func TestDecodeFileRoundTrip(t *testing.T) {
	const want = "otpauth-migration://offline?data=CiQKEHRlc3Qtc2VjcmV0LWJ5dGVzEgtUZXN0OnVzZXIYASABKAEwAjgBQAFIAZgBAgE%3D"

	code, err := qr.Encode(want, qr.M)
	if err != nil {
		t.Fatalf("qr.Encode() error = %v", err)
	}

	path := filepath.Join(t.TempDir(), "qr.png")
	if err := os.WriteFile(path, code.PNG(), 0600); err != nil {
		t.Fatalf("write png: %v", err)
	}

	got, err := DecodeFile(path)
	if err != nil {
		t.Fatalf("DecodeFile() error = %v", err)
	}
	if got != want {
		t.Fatalf("DecodeFile() = %q, want %q", got, want)
	}
}

func TestDecodeFileNotQR(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blank.png")
	code, err := qr.Encode("hello", qr.L)
	if err != nil {
		t.Fatalf("qr.Encode() error = %v", err)
	}
	if err := os.WriteFile(path, code.PNG(), 0600); err != nil {
		t.Fatalf("write png: %v", err)
	}
	if got, err := DecodeFile(path); err != nil || got != "hello" {
		t.Fatalf("DecodeFile() = %q, %v", got, err)
	}

	bad := filepath.Join(t.TempDir(), "bad.png")
	if err := os.WriteFile(bad, []byte("not an image"), 0600); err != nil {
		t.Fatalf("write bad file: %v", err)
	}
	if _, err := DecodeFile(bad); err == nil {
		t.Fatal("DecodeFile() on non-image expected error")
	}
	if _, err := DecodeFile(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Fatal("DecodeFile() on missing file expected error")
	}
}
