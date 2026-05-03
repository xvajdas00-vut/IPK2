// Receiver side of the data transfer phase: in-order delivery with
// cumulative ACKs (Go-Back-N).
package session

import (
	"errors"
	"fmt"
	"io"
	"time"

	"ipk-rdt/internal/protocol"
	"ipk-rdt/internal/transport"
)

// Receive consumes the data stream from the established session into w.
// Must be called only after a successful ServerHandshake.
// inactivityTimeout bounds periods without protocol progress.
func Receive(sess *ServerSession, w io.Writer, inactivityTimeout time.Duration) error {
	var expected uint32 = 0
	lastProgress := time.Now()

	sendACK := func(ack uint32, withFIN bool) error {
		flags := protocol.FlagACK
		if withFIN {
			flags |= protocol.FlagFIN
		}
		h := protocol.Header{ConnID: sess.ConnID, Ack: ack, Flags: flags}
		return sess.Conn.SendTo(h, nil, sess.Peer)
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

		// DATA segment: deliver if in-order, otherwise re-ACK current expected.
		if h.HasFlag(protocol.FlagDATA) {
			if h.Seq == expected {
				if _, err := w.Write(payload); err != nil {
					return fmt.Errorf("write output: %w", err)
				}
				expected++
				lastProgress = time.Now()
			}
			// In-order, duplicate, or out-of-order: always ACK the current expected.
			if err := sendACK(expected, false); err != nil {
				return fmt.Errorf("send ACK: %w", err)
			}
			continue
		}

		// FIN: only accept if it is the next in-order segment.
		if h.HasFlag(protocol.FlagFIN) {
			if h.Seq != expected {
				// Out-of-order FIN: keep waiting for the missing data.
				_ = sendACK(expected, false)
				continue
			}
			expected++ // FIN consumes one sequence slot
			lastProgress = time.Now()
			// Send FIN+ACK and enter brief grace period for the sender's final ACK.
			if err := sendACK(expected, true); err != nil {
				return fmt.Errorf("send FIN-ACK: %w", err)
			}
			return waitForFinalACK(sess, expected, inactivityTimeout)
		}

		// Late SYN, stray ACK, etc.: ignore.
	}
}

// waitForFinalACK waits up to inactivityTimeout for the senders final ACK.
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