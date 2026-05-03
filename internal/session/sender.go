// Sender side of the data transfer phase: Go-Back-N with cumulative ACKs.
package session

import (
	"errors"
	"fmt"
	"io"
	"time"

	"ipk-rdt/internal/protocol"
	"ipk-rdt/internal/transport"
)

// WindowSize is the maximum number of unacknowledged segments in flight.
const WindowSize = 8

// FastRetransmitDupAcks is the number of duplicate ACKs (after the first)
// that triggers an immediate retransmit of inflight[base] without waiting
// for the RTO timer.
const FastRetransmitDupAcks = 2

// Send streams r to the peer over an established session and terminates the
// session with a FIN/FIN-ACK/ACK exchange. Must be called only after a
// successful ClientHandshake on conn. inactivityTimeout bounds periods
// without protocol progress.
func Send(conn *transport.Conn, connID uint32, r io.Reader, inactivityTimeout time.Duration) error {
	inflight := map[uint32][]byte{}
	var base, next uint32 = 0, 0
	inputClosed := false
	finSent := false
	var finSeq uint32

	// Duplicate-ACK tracking for fast retransmit.
	dupAcks := 0

	rto := RTOInitial
	lastProgress := time.Now()

	sendDATA := func(seq uint32, payload []byte) error {
		h := protocol.Header{ConnID: connID, Seq: seq, Flags: protocol.FlagDATA}
		return conn.Send(h, payload)
	}
	sendFIN := func(seq uint32) error {
		h := protocol.Header{ConnID: connID, Seq: seq, Flags: protocol.FlagFIN}
		return conn.Send(h, nil)
	}
	sendFinalACK := func(ack uint32) error {
		h := protocol.Header{ConnID: connID, Ack: ack, Flags: protocol.FlagACK}
		return conn.Send(h, nil)
	}

	for {
		// Refill window from input until full or EOF.
		for !inputClosed && (next-base) < WindowSize {
			buf := make([]byte, protocol.MaxPayload)
			n, err := r.Read(buf)
			if n > 0 {
				payload := buf[:n]
				inflight[next] = payload
				if err := sendDATA(next, payload); err != nil {
					return fmt.Errorf("send DATA: %w", err)
				}
				next++
			}
			if errors.Is(err, io.EOF) {
				inputClosed = true
				break
			}
			if err != nil {
				return fmt.Errorf("read input: %w", err)
			}
		}

		// After EOF and all DATA acked, send FIN once.
		if inputClosed && base == next && !finSent {
			finSeq = next
			inflight[finSeq] = nil
			if err := sendFIN(finSeq); err != nil {
				return fmt.Errorf("send FIN: %w", err)
			}
			next++
			finSent = true
		}

		// Wait for ACK (or timeout).
		wait := capWait(rto, lastProgress.Add(inactivityTimeout))
		if wait <= 0 {
			return fmt.Errorf("send: no progress for %v", inactivityTimeout)
		}
		h, _, err := recvMatching(conn, connID, nil, wait)
		if errors.Is(err, transport.ErrTimeout) {
			// RTO fired: retransmit only the head. The receiver buffers
			// out-of-order packets, so subsequent in-flight segments do
			// not need re-sending — only the missing head matters.
			if payload, ok := inflight[base]; ok {
				if finSent && base == finSeq {
					_ = sendFIN(base)
				} else {
					_ = sendDATA(base, payload)
				}
			}
			rto = nextRTO(rto)
			continue
		}
		if err != nil {
			return fmt.Errorf("send: recv: %w", err)
		}

		// Process incoming packet.
		if !h.HasFlag(protocol.FlagACK) {
			continue // we only care about ACK packets
		}
		// FIN+ACK from peer = teardown step 2: send final pure ACK and exit.
		if h.HasFlag(protocol.FlagFIN) && finSent && h.Ack > finSeq {
			_ = sendFinalACK(h.Ack)
			return nil
		}
		// Plain ACK that advances the window.
		if h.Ack > base {
			for s := base; s < h.Ack && s < next; s++ {
				delete(inflight, s)
			}
			base = h.Ack
			rto = RTOInitial
			lastProgress = time.Now()
			dupAcks = 0
			continue
		}
		// Duplicate ACK at current base: receiver is missing exactly base.
		// After two duplicates, fast-retransmit it without waiting for RTO.
		if h.Ack == base && base < next {
			dupAcks++
			if dupAcks >= FastRetransmitDupAcks {
				if payload, ok := inflight[base]; ok {
					if finSent && base == finSeq {
						_ = sendFIN(base)
					} else {
						_ = sendDATA(base, payload)
					}
				}
				dupAcks = 0
			}
		}
		// Stale ACK (h.Ack < base) is ignored entirely.
	}
}