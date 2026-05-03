// Receiver side: in-order delivery with selective buffering of
// out-of-order DATA. Cumulative ACKs after every received packet.
package session

import (
	"errors"
	"fmt"
	"io"
	"time"

	"ipk-rdt/internal/protocol"
	"ipk-rdt/internal/transport"
)

// ReceiveBufferSize bounds the number of out-of-order packets the receiver
// will hold while waiting for the missing in-order one.
const ReceiveBufferSize = 64

// Receive consumes the data stream from the established session into w.
// Must be called only after a successful ServerHandshake.
// inactivityTimeout bounds periods without protocol progress.
func Receive(sess *ServerSession, w io.Writer, inactivityTimeout time.Duration) error {
	var expected uint32 = 0
	buffered := map[uint32][]byte{} // out-of-order DATA waiting for the gap to fill
	finBuffered := false            // out-of-order FIN seen
	var finBufferedSeq uint32
	lastProgress := time.Now()

	sendACK := func(ack uint32, withFIN bool) error {
		flags := protocol.FlagACK
		if withFIN {
			flags |= protocol.FlagFIN
		}
		h := protocol.Header{ConnID: sess.ConnID, Ack: ack, Flags: flags}
		return sess.Conn.SendTo(h, nil, sess.Peer)
	}

	// drainBuffer flushes any consecutive buffered packets that follow
	// `expected`, advancing it as it goes. Returns true if FIN was reached.
	drainBuffer := func() (bool, error) {
		for {
			data, ok := buffered[expected]
			if !ok {
				break
			}
			if _, err := w.Write(data); err != nil {
				return false, err
			}
			delete(buffered, expected)
			expected++
		}
		if finBuffered && finBufferedSeq == expected {
			expected++
			return true, nil
		}
		return false, nil
	}

	for {
		wait := time.Until(lastProgress.Add(inactivityTimeout))
		if wait <= 0 {
			return fmt.Errorf("receive: no progress for %v", inactivityTimeout)
		}
		h, payload, err := recvMatching(sess.Conn, sess.ConnID, sess.Peer, wait)
		if errors.Is(err, transport.ErrTimeout) {
			return fmt.Errorf("receive: no progress for %v", inactivityTimeout)
		}
		if err != nil {
			return fmt.Errorf("receive: recv: %w", err)
		}

		if h.HasFlag(protocol.FlagDATA) {
			switch {
			case h.Seq == expected:
				if _, err := w.Write(payload); err != nil {
					return fmt.Errorf("write output: %w", err)
				}
				expected++
				reachedFIN, err := drainBuffer()
				if err != nil {
					return fmt.Errorf("write output: %w", err)
				}
				lastProgress = time.Now()
				if reachedFIN {
					if err := sendACK(expected, true); err != nil {
						return fmt.Errorf("send FIN-ACK: %w", err)
					}
					return waitForFinalACK(sess, expected, inactivityTimeout)
				}
			case h.Seq > expected && h.Seq < expected+ReceiveBufferSize:
				// Buffer out-of-order packet (only if not already buffered).
				if _, dup := buffered[h.Seq]; !dup {
					// Copy because the underlying buf is reused on next Recv.
					cp := make([]byte, len(payload))
					copy(cp, payload)
					buffered[h.Seq] = cp
					lastProgress = time.Now()
				}
			default:
				// duplicate (Seq < expected) or far ahead: drop
			}
			if err := sendACK(expected, false); err != nil {
				return fmt.Errorf("send ACK: %w", err)
			}
			continue
		}

		if h.HasFlag(protocol.FlagFIN) {
			switch {
			case h.Seq == expected:
				expected++
				reachedFIN, err := drainBuffer()
				if err != nil {
					return err
				}
				_ = reachedFIN // already past the FIN seq slot, nothing more to drain
				lastProgress = time.Now()
				if err := sendACK(expected, true); err != nil {
					return fmt.Errorf("send FIN-ACK: %w", err)
				}
				return waitForFinalACK(sess, expected, inactivityTimeout)
			case h.Seq > expected && h.Seq < expected+ReceiveBufferSize:
				finBuffered = true
				finBufferedSeq = h.Seq
				lastProgress = time.Now()
			}
			_ = sendACK(expected, false)
			continue
		}

		// Late SYN, stray ACK, etc.: ignore.
	}
}

// waitForFinalACK waits up to inactivityTimeout for the senderss final ACK.
// If the sender retransmits FIN (because our FIN-ACK was lost), we resend
// FIN-ACK.
func waitForFinalACK(sess *ServerSession, expected uint32, inactivityTimeout time.Duration) error {
	deadline := time.Now().Add(inactivityTimeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil // graceful exit even if final ACK was lost
		}
		h, _, err := recvMatching(sess.Conn, sess.ConnID, sess.Peer, remaining)
		if errors.Is(err, transport.ErrTimeout) {
			return nil
		}
		if err != nil {
			if !isDecodeError(err) {
				return err
			}
			continue
		}
		if h.HasFlag(protocol.FlagFIN) && !h.HasFlag(protocol.FlagACK) {
			// Sender retransmitted FIN, re-send FIN-ACK.
			finack := protocol.Header{
				ConnID: sess.ConnID,
				Ack:    expected,
				Flags:  protocol.FlagFIN | protocol.FlagACK,
			}
			_ = sess.Conn.SendTo(finack, nil, sess.Peer)
			continue
		}
		if h.HasFlag(protocol.FlagACK) && !h.HasFlag(protocol.FlagFIN) && h.Ack >= expected {
			return nil
		}
	}
}