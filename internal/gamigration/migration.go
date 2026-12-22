// Package gamigration decodes Google Authenticator's "Transfer accounts"
// export format: otpauth-migration://offline?data=<base64 protobuf>.
//
// The protobuf schema (from Google Authenticator) is:
//
//	message MigrationPayload {
//	  message OtpParameters {
//	    bytes   secret    = 1;
//	    string  name      = 2;
//	    string  issuer    = 3;
//	    enum Algorithm { ALGORITHM_UNSPECIFIED = 0; SHA1 = 1; SHA256 = 2; SHA512 = 3; MD5 = 4; }
//	    enum DigitCount { DIGIT_COUNT_UNSPECIFIED = 0; SIX = 1; EIGHT = 2; }
//	    enum OtpType { OTP_TYPE_UNSPECIFIED = 0; HOTP = 1; TOTP = 2; }
//	    Algorithm algorithm = 4;
//	    DigitCount digits   = 5;
//	    OtpType type        = 6;
//	    int64 counter       = 7;
//	  }
//	  repeated OtpParameters otp_parameters = 1;
//	  int32 version     = 2;
//	  int32 batch_size  = 3;
//	  int32 batch_index = 4;
//	  int32 batch_id    = 5;
//	}
package gamigration

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	TypeHOTP = 1
	TypeTOTP = 2
)

const (
	AlgoSHA1   = 1
	AlgoSHA256 = 2
	AlgoSHA512 = 3
	AlgoMD5    = 4
)

// Params is a single OtpParameters entry from a migration payload.
type Params struct {
	Secret    []byte
	Name      string
	Issuer    string
	Algorithm int
	Digits    int
	Type      int
	Counter   int64
}

// Payload is a decoded MigrationPayload.
type Payload struct {
	Params     []Params
	Version    int
	BatchSize  int
	BatchIndex int
	BatchID    int
}

var errTruncated = errors.New("unexpected end of protobuf data")

// Label returns the display label of the account: the entry name, falling
// back to the issuer when the name is empty.
func (p Params) Label() string {
	if name := strings.TrimSpace(p.Name); name != "" {
		return name
	}
	if issuer := strings.TrimSpace(p.Issuer); issuer != "" {
		return issuer
	}
	return ""
}

// AlgorithmName maps the protobuf enum to the name used by the mfa database.
// It returns "" for algorithms mfa cannot generate codes for.
func (p Params) AlgorithmName() string {
	switch p.Algorithm {
	case 0, AlgoSHA1:
		return "SHA1"
	case AlgoSHA256:
		return "SHA256"
	case AlgoSHA512:
		return "SHA512"
	default:
		return ""
	}
}

// DigitCount returns 6 or 8, applying Google Authenticator's default of 6.
func (p Params) DigitCount() int {
	if p.Digits == 2 {
		return 8
	}
	return 6
}

// IsHOTP reports whether the entry is counter based rather than time based.
func (p Params) IsHOTP() bool { return p.Type == TypeHOTP }

// DecodeURI parses an otpauth-migration:// URI and returns its payload.
func DecodeURI(uri string) (*Payload, error) {
	raw := strings.TrimSpace(uri)
	raw = strings.ReplaceAll(raw, "&amp;", "&")
	if !strings.HasPrefix(strings.ToLower(raw), "otpauth-migration://") {
		return nil, errors.New("not an otpauth-migration:// URI")
	}

	query := raw
	if i := strings.IndexByte(query, '?'); i >= 0 {
		query = query[i+1:]
	} else {
		return nil, errors.New("migration URI has no data parameter")
	}
	if i := strings.IndexByte(query, '#'); i >= 0 {
		query = query[:i]
	}

	data := ""
	for _, part := range strings.Split(query, "&") {
		key, value, ok := strings.Cut(part, "=")
		if !ok || key != "data" {
			continue
		}
		if decoded, err := url.PathUnescape(value); err == nil {
			value = decoded
		}
		data = value
	}
	if data == "" {
		return nil, errors.New("migration URI has no data parameter")
	}

	rawBytes, err := decodeBase64(data)
	if err != nil {
		return nil, fmt.Errorf("invalid migration data: %w", err)
	}
	return Parse(rawBytes)
}

// Parse decodes the raw protobuf bytes of a MigrationPayload.
func Parse(data []byte) (*Payload, error) {
	p := &Payload{}
	r := &reader{b: data}
	for !r.done() {
		key, err := r.varint()
		if err != nil {
			return nil, err
		}
		field, wire := key>>3, key&7

		if field == 1 && wire == 2 {
			sub, err := r.lengthDelimited()
			if err != nil {
				return nil, err
			}
			params, err := parseParams(sub)
			if err != nil {
				return nil, err
			}
			p.Params = append(p.Params, params)
			continue
		}

		if wire == 0 {
			v, err := r.varint()
			if err != nil {
				return nil, err
			}
			switch field {
			case 2:
				p.Version = int(v)
			case 3:
				p.BatchSize = int(v)
			case 4:
				p.BatchIndex = int(v)
			case 5:
				p.BatchID = int(v)
			}
			continue
		}

		if err := r.skip(wire); err != nil {
			return nil, err
		}
	}

	if len(p.Params) == 0 && p.Version == 0 && p.BatchSize == 0 {
		return nil, errors.New("migration payload is empty or not a Google Authenticator export")
	}
	return p, nil
}

func parseParams(data []byte) (Params, error) {
	var p Params
	r := &reader{b: data}
	for !r.done() {
		key, err := r.varint()
		if err != nil {
			return p, err
		}
		field, wire := key>>3, key&7

		if wire == 0 {
			v, err := r.varint()
			if err != nil {
				return p, err
			}
			switch field {
			case 4:
				p.Algorithm = int(v)
			case 5:
				p.Digits = int(v)
			case 6:
				p.Type = int(v)
			case 7:
				p.Counter = int64(v)
			}
			continue
		}

		if wire == 2 {
			v, err := r.lengthDelimited()
			if err != nil {
				return p, err
			}
			switch field {
			case 1:
				p.Secret = append([]byte(nil), v...)
			case 2:
				p.Name = string(v)
			case 3:
				p.Issuer = string(v)
			}
			continue
		}

		if err := r.skip(wire); err != nil {
			return p, err
		}
	}
	return p, nil
}

func decodeBase64(s string) ([]byte, error) {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if s == "" {
		return nil, errors.New("empty data")
	}

	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	var lastErr error
	for _, enc := range encodings {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		} else {
			lastErr = err
		}
	}
	return nil, lastErr
}

type reader struct {
	b   []byte
	pos int
}

func (r *reader) done() bool { return r.pos >= len(r.b) }

func (r *reader) varint() (uint64, error) {
	var v uint64
	for shift := uint(0); shift < 64; shift += 7 {
		if r.pos >= len(r.b) {
			return 0, errTruncated
		}
		c := r.b[r.pos]
		r.pos++
		v |= uint64(c&0x7f) << shift
		if c < 0x80 {
			return v, nil
		}
	}
	return 0, errors.New("protobuf varint is too long")
}

func (r *reader) lengthDelimited() ([]byte, error) {
	n, err := r.varint()
	if err != nil {
		return nil, err
	}
	if n > uint64(len(r.b)-r.pos) {
		return nil, errTruncated
	}
	out := r.b[r.pos : r.pos+int(n)]
	r.pos += int(n)
	return out, nil
}

func (r *reader) skip(wire uint64) error {
	switch wire {
	case 0:
		_, err := r.varint()
		return err
	case 1:
		if len(r.b)-r.pos < 8 {
			return errTruncated
		}
		r.pos += 8
		return nil
	case 2:
		_, err := r.lengthDelimited()
		return err
	case 5:
		if len(r.b)-r.pos < 4 {
			return errTruncated
		}
		r.pos += 4
		return nil
	default:
		return fmt.Errorf("unsupported protobuf wire type %d", wire)
	}
}
