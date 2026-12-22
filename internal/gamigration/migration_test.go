package gamigration

import (
	"bytes"
	"encoding/base64"
	"net/url"
	"testing"
)

// --- tiny protobuf encoder used only by the tests ---

func appendVarint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

func appendTag(b []byte, field, wire uint64) []byte {
	return appendVarint(b, field<<3|wire)
}

func appendBytesField(b []byte, field uint64, v []byte) []byte {
	b = appendTag(b, field, 2)
	b = appendVarint(b, uint64(len(v)))
	return append(b, v...)
}

func appendStringField(b []byte, field uint64, v string) []byte {
	return appendBytesField(b, field, []byte(v))
}

func appendVarintField(b []byte, field, v uint64) []byte {
	b = appendTag(b, field, 0)
	return appendVarint(b, v)
}

type testEntry struct {
	secret    []byte
	name      string
	issuer    string
	algorithm int
	digits    int
	typ       int
	counter   int64
}

func encodeEntry(e testEntry) []byte {
	var b []byte
	if len(e.secret) > 0 {
		b = appendBytesField(b, 1, e.secret)
	}
	if e.name != "" {
		b = appendStringField(b, 2, e.name)
	}
	if e.issuer != "" {
		b = appendStringField(b, 3, e.issuer)
	}
	if e.algorithm != 0 {
		b = appendVarintField(b, 4, uint64(e.algorithm))
	}
	if e.digits != 0 {
		b = appendVarintField(b, 5, uint64(e.digits))
	}
	if e.typ != 0 {
		b = appendVarintField(b, 6, uint64(e.typ))
	}
	if e.counter != 0 {
		b = appendVarintField(b, 7, uint64(e.counter))
	}
	return b
}

func encodePayload(entries []testEntry) []byte {
	var b []byte
	for _, e := range entries {
		b = appendBytesField(b, 1, encodeEntry(e))
	}
	b = appendVarintField(b, 2, 1)      // version
	b = appendVarintField(b, 3, 2)      // batch_size
	b = appendVarintField(b, 4, 1)      // batch_index
	b = appendVarintField(b, 5, 123456) // batch_id
	return b
}

func TestDecodeURI(t *testing.T) {
	entries := []testEntry{
		{
			secret:    []byte("Hello!\xde\xad\xbe\xef"),
			name:      "Google:alice@gmail.com",
			issuer:    "Google",
			algorithm: AlgoSHA1,
			digits:    1,
			typ:       TypeTOTP,
		},
		{
			secret:    []byte{0x48, 0x65, 0x6c, 0x6c, 0x6f, 0x21, 0xde, 0xad, 0xbe, 0xef},
			issuer:    "GitHub",
			algorithm: AlgoSHA256,
			digits:    2,
			typ:       TypeTOTP,
		},
		{
			secret:    []byte{0x01, 0x02, 0x03, 0x04, 0x05},
			name:      "Legacy:hotp",
			issuer:    "Legacy",
			algorithm: AlgoSHA1,
			digits:    1,
			typ:       TypeHOTP,
			counter:   42,
		},
	}

	raw := encodePayload(entries)
	// Add an unknown length-delimited field to make sure it is skipped.
	raw = appendBytesField(raw, 9, []byte{1, 2, 3})

	encoded := base64.StdEncoding.EncodeToString(raw)
	uri := "otpauth-migration://offline?data=" + url.QueryEscape(encoded)

	p, err := DecodeURI(uri)
	if err != nil {
		t.Fatalf("DecodeURI() error = %v", err)
	}
	if p.Version != 1 || p.BatchSize != 2 || p.BatchIndex != 1 || p.BatchID != 123456 {
		t.Fatalf("unexpected metadata: %+v", p)
	}
	if len(p.Params) != 3 {
		t.Fatalf("got %d params, want 3", len(p.Params))
	}

	first := p.Params[0]
	if !bytes.Equal(first.Secret, entries[0].secret) {
		t.Errorf("secret = %x, want %x", first.Secret, entries[0].secret)
	}
	if first.Label() != "Google:alice@gmail.com" {
		t.Errorf("label = %q", first.Label())
	}
	if first.AlgorithmName() != "SHA1" || first.DigitCount() != 6 || first.IsHOTP() {
		t.Errorf("unexpected first params: %+v", first)
	}

	second := p.Params[1]
	if second.Label() != "GitHub" {
		t.Errorf("issuer fallback label = %q, want GitHub", second.Label())
	}
	if second.AlgorithmName() != "SHA256" || second.DigitCount() != 8 || second.IsHOTP() {
		t.Errorf("unexpected second params: %+v", second)
	}

	third := p.Params[2]
	if !third.IsHOTP() || third.Counter != 42 {
		t.Errorf("unexpected third params: %+v", third)
	}
}

func TestDecodeURIBase64Variants(t *testing.T) {
	// Secret chosen so the base64 payload contains '+' and '/' characters.
	secret := []byte{0xfb, 0xff, 0xbf, 0x00, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60}
	raw := encodePayload([]testEntry{{secret: secret, name: "x", issuer: "y", algorithm: 1, digits: 1, typ: 2}})
	encoded := base64.StdEncoding.EncodeToString(raw)

	cases := map[string]string{
		"url-escaped padded": "otpauth-migration://offline?data=" + url.QueryEscape(encoded),
		"raw plus padded":    "otpauth-migration://offline?data=" + encoded,
		"raw plus unpadded":  "otpauth-migration://offline?data=" + base64.RawStdEncoding.EncodeToString(raw),
		"url-safe unpadded":  "otpauth-migration://offline?data=" + base64.RawURLEncoding.EncodeToString(raw),
		"html escaped amp":   "otpauth-migration://offline?data=" + url.QueryEscape(encoded) + "&amp;x=1",
	}
	for name, uri := range cases {
		t.Run(name, func(t *testing.T) {
			p, err := DecodeURI(uri)
			if err != nil {
				t.Fatalf("DecodeURI() error = %v", err)
			}
			if len(p.Params) != 1 || !bytes.Equal(p.Params[0].Secret, secret) {
				t.Fatalf("decoded params = %+v", p.Params)
			}
		})
	}
}

func TestDecodeURIInvalid(t *testing.T) {
	cases := []string{
		"",
		"otpauth://totp/foo?secret=JBSWY3DPEHPK3PXP",
		"otpauth-migration://offline",
		"otpauth-migration://offline?data=",
		"otpauth-migration://offline?data=%%%",
		"otpauth-migration://offline?data=" + base64.StdEncoding.EncodeToString([]byte("not a protobuf")),
		"otpauth-migration://offline?data=" + base64.StdEncoding.EncodeToString(nil),
	}
	for _, uri := range cases {
		if _, err := DecodeURI(uri); err == nil {
			t.Errorf("DecodeURI(%q) expected error, got nil", uri)
		}
	}
}

func TestAlgorithmAndDigitsMapping(t *testing.T) {
	if got := (Params{Algorithm: 0}).AlgorithmName(); got != "SHA1" {
		t.Errorf("unspecified algorithm = %q, want SHA1", got)
	}
	if got := (Params{Algorithm: AlgoSHA512}).AlgorithmName(); got != "SHA512" {
		t.Errorf("SHA512 mapping = %q", got)
	}
	if got := (Params{Algorithm: AlgoMD5}).AlgorithmName(); got != "" {
		t.Errorf("MD5 should be unsupported, got %q", got)
	}
	if got := (Params{}).DigitCount(); got != 6 {
		t.Errorf("default digits = %d, want 6", got)
	}
	if got := (Params{Digits: 2}).DigitCount(); got != 8 {
		t.Errorf("8-digit mapping = %d, want 8", got)
	}
}
