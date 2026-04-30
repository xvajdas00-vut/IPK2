// Wire format for ipk-rdt protocol packets.

package protocol

import (
	"encoding/binary"
	"errors"
)

// Sizes and limits.
const (
	HeaderSize  = 20   // fixed header length in bytes
	MaxPayload  = 1180 // 1200 (UDP cap) - 20 (header)
	MaxDatagram = HeaderSize + MaxPayload
)

// Flag bits placed in the 1-byte Flags field.
// (this way can be easily combined with OR operator)
const (
	FlagSYN  uint8 = 1 << 0 // 0000 0001
	FlagACK  uint8 = 1 << 1 // 0000 0010
	FlagFIN  uint8 = 1 << 2 // 0000 0100
	FlagDATA uint8 = 1 << 3 // 0000 1000
)

// Byte offsets of header fields within a datagram.
const (
	offConnID   = 0
	offSeq      = 4
	offAck      = 8
	offFlags    = 12
	offLength   = 13
	offRsv      = 15
	offChecksum = 16
)

// Errors returned by Decode.
var (
	ErrTruncated  = errors.New("packet shorter than header")
	ErrBadLength  = errors.New("invalid length field")
	ErrChecksum   = errors.New("checksum mismatch")
	ErrOversize   = errors.New("payload exceeds maximum")
)

// Header is the parsed form of a packet header.
// Length is set automatically by Encode from the payload size.
type Header struct {
	ConnID uint32
	Seq    uint32
	Ack    uint32
	Flags  uint8
}

// HasFlag reports whether all bits in mask are set in h.Flags.
func (h Header) HasFlag(mask uint8) bool {
	return h.Flags&mask == mask
}

// Encode serializes h plus payload into a freshly allocated datagram.
// It fills in the length field and the checksum.
func Encode(h Header, payload []byte) ([]byte, error) {
	if len(payload) > MaxPayload {
		return nil, ErrOversize
	}
	buf := make([]byte, HeaderSize+len(payload))

	binary.BigEndian.PutUint32(buf[offConnID:], h.ConnID)
	binary.BigEndian.PutUint32(buf[offSeq:], h.Seq)
	binary.BigEndian.PutUint32(buf[offAck:], h.Ack)
	buf[offFlags] = h.Flags
	binary.BigEndian.PutUint16(buf[offLength:], uint16(len(payload)))
	buf[offRsv] = 0
	// Checksum field stays zero while we hash.
	copy(buf[HeaderSize:], payload)
	binary.BigEndian.PutUint32(buf[offChecksum:], computeCRC(buf))
	return buf, nil
}

// Decode parses a datagram. It returns the header and a sub-slice of buf
// containing the payload. The caller MUST treat the payload as valid only
// until buf is reused.
func Decode(buf []byte) (Header, []byte, error) {
	if len(buf) < HeaderSize {
		return Header{}, nil, ErrTruncated
	}

	length := binary.BigEndian.Uint16(buf[offLength:])
	if int(length) > MaxPayload || HeaderSize+int(length) != len(buf) {
		return Header{}, nil, ErrBadLength
	}

	// Verify checksum: zero out the field, recompute, compare.
	got := binary.BigEndian.Uint32(buf[offChecksum:])
	binary.BigEndian.PutUint32(buf[offChecksum:], 0)
	want := computeCRC(buf)
	binary.BigEndian.PutUint32(buf[offChecksum:], got)
	if got != want {
		return Header{}, nil, ErrChecksum
	}

	h := Header{
		ConnID: binary.BigEndian.Uint32(buf[offConnID:]),
		Seq:    binary.BigEndian.Uint32(buf[offSeq:]),
		Ack:    binary.BigEndian.Uint32(buf[offAck:]),
		Flags:  buf[offFlags],
	}
	return h, buf[HeaderSize:], nil
}