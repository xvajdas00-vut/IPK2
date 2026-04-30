package protocol

import (
	"bytes"
	"errors"
	"testing"
)

// roundTrip encodes then decodes; the result must equal the input.
func TestEncodeDecode_RoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		header  Header
		payload []byte
	}{
		{"empty payload", Header{ConnID: 0xDEADBEEF, Flags: FlagSYN}, nil},
		{"small data", Header{ConnID: 1, Seq: 42, Flags: FlagDATA}, []byte("hello")},
		{"max payload", Header{ConnID: 7, Seq: 100, Flags: FlagDATA}, bytes.Repeat([]byte{0xAB}, MaxPayload)},
		{"all flags", Header{Flags: FlagSYN | FlagACK | FlagFIN | FlagDATA, Ack: 99}, []byte("x")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf, err := Encode(tc.header, tc.payload)
			if err != nil {
				t.Fatalf("Encode failed: %v", err)
			}
			h, payload, err := Decode(buf)
			if err != nil {
				t.Fatalf("Decode failed: %v", err)
			}
			if h != tc.header {
				t.Errorf("header mismatch: got %+v want %+v", h, tc.header)
			}
			if !bytes.Equal(payload, tc.payload) {
				t.Errorf("payload mismatch: got %q want %q", payload, tc.payload)
			}
		})
	}
}

// Encode must reject payloads that exceed the maximum size.
func TestEncode_TooBig(t *testing.T) {
	_, err := Encode(Header{}, make([]byte, MaxPayload+1))
	if !errors.Is(err, ErrOversize) {
		t.Errorf("got %v, want ErrOversize", err)
	}
}

// A datagram shorter than the header must be rejected.
func TestDecode_Truncated(t *testing.T) {
	_, _, err := Decode(make([]byte, HeaderSize-1))
	if !errors.Is(err, ErrTruncated) {
		t.Errorf("got %v, want ErrTruncated", err)
	}
}

// Length field that disagrees with the actual datagram length must fail.
func TestDecode_BadLength(t *testing.T) {
	buf, _ := Encode(Header{ConnID: 1, Flags: FlagDATA}, []byte("hello"))
	// Trim one byte off the end; length field still says 5.
	_, _, err := Decode(buf[:len(buf)-1])
	if !errors.Is(err, ErrBadLength) {
		t.Errorf("got %v, want ErrBadLength", err)
	}
}

// Flipping any byte must be detected by the checksum.
func TestDecode_CorruptByte(t *testing.T) {
	buf, _ := Encode(Header{ConnID: 0xCAFEBABE, Seq: 7, Flags: FlagDATA}, []byte("payload"))
	buf[HeaderSize] ^= 0xFF // flip first payload byte
	_, _, err := Decode(buf)
	if !errors.Is(err, ErrChecksum) {
		t.Errorf("got %v, want ErrChecksum", err)
	}
}

// HasFlag must check that ALL bits in the mask are set.
func TestHasFlag(t *testing.T) {
	h := Header{Flags: FlagSYN | FlagACK}
	if !h.HasFlag(FlagSYN) {
		t.Error("expected SYN to be set")
	}
	if !h.HasFlag(FlagSYN | FlagACK) {
		t.Error("expected SYN+ACK to be set")
	}
	if h.HasFlag(FlagFIN) {
		t.Error("FIN should not be set")
	}
	if h.HasFlag(FlagSYN | FlagFIN) {
		t.Error("SYN+FIN combination should not match")
	}
}

// Sanity: header size constant matches the actual layout.
func TestHeaderSize(t *testing.T) {
	buf, _ := Encode(Header{}, nil)
	if len(buf) != HeaderSize {
		t.Errorf("empty datagram is %d bytes, want %d", len(buf), HeaderSize)
	}
}