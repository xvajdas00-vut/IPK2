// Package protocol implements the ipk-rdt wire format.
//
// This file provides a thin wrapper around CRC32 (IEEE) used as the
// integrity check for every datagram. The checksum is computed over the
// full datagram (header + payload) with the checksum field set to zero.
package protocol

import "hash/crc32"

// computeCRC returns the CRC32 of buf.
func computeCRC(buf []byte) uint32 {
	return crc32.ChecksumIEEE(buf)
}