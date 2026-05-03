// Package session implements the stateful parts of the ipk-rdt protocol:
// handshake, data transfer, and teardown. It sits on top of transport.
package session

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"

	"ipk-rdt/internal/protocol"
	"ipk-rdt/internal/transport"
)

// Retransmission constants.
const (
	RTOInitial = 200 * time.Millisecond
	RTOMax     = 2000 * time.Millisecond
	MaxRetries = 5
)

// ErrHandshakeFailed is returned when a handshake cannot complete.
var ErrHandshakeFailed = errors.New("handshake failed")

// ServerSession is the result of a successful server-side handshake.
// It contains everything the data-transfer layer needs.
type ServerSession struct {
	Conn   *transport.Conn // listening UDP socket
	Peer   *net.UDPAddr    // locked client address
	ConnID uint32          // negotiated connection identifier
}

// ClientHandshake performs the 3-way handshake from the client side over
// a Dial-ed connection. It picks a random non-zero connID, sends SYN,
// waits for SYN-ACK with retransmit, and finally sends ACK.
// The whole exchange is bounded by sessionTimeout.
func ClientHandshake(conn *transport.Conn, sessionTimeout time.Duration) (uint32, error) {
	connID, err := newConnID()
	if err != nil {
		return 0, err
	}
	syn := protocol.Header{
		ConnID: connID,
		Flags:  protocol.FlagSYN,
	}
	deadline := time.Now().Add(sessionTimeout)
	rto := RTOInitial

	for attempt := 0; attempt <= MaxRetries; attempt++ {
		if err := conn.Send(syn, nil); err != nil {
			return 0, fmt.Errorf("%w: send SYN: %v", ErrHandshakeFailed, err)
		}
		// Wait at most min(rto, remaining-deadline) for SYN-ACK.
		wait := capWait(rto, deadline)
		if wait <= 0 {
			break
		}
		h, _, err := recvMatching(conn, connID, nil, wait)
		if errors.Is(err, transport.ErrTimeout) {
			rto = nextRTO(rto)
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("%w: %v", ErrHandshakeFailed, err)
		}
		// We got something matching our connID. Must be SYN-ACK.
		if !h.HasFlag(protocol.FlagSYN | protocol.FlagACK) {
			// Stray packet. Ignore.
			continue
		}
		// Send final ACK and we are done.
		ack := protocol.Header{
			ConnID: connID,
			Flags:  protocol.FlagACK,
		}
		if err := conn.Send(ack, nil); err != nil {
			return 0, fmt.Errorf("%w: send ACK: %v", ErrHandshakeFailed, err)
		}
		return connID, nil
	}
	return 0, fmt.Errorf("%w: peer unresponsive", ErrHandshakeFailed)
}

// ServerHandshake performs the 3-way handshake from the server side over
// a Listen-ing socket. It waits for an initial SYN, locks onto that peer,
// sends SYN-ACK, and waits for the final ACK with retransmit.
// Bounded by sessionTimeout.
func ServerHandshake(conn *transport.Conn, sessionTimeout time.Duration) (*ServerSession, error) {
	deadline := time.Now().Add(sessionTimeout)

	// Wait for the first valid SYN, ignore everything else.
	syn, peer, err := waitForSYN(conn, deadline)
	if err != nil {
		return nil, err
	}

	// Send SYN-ACK and wait for the final ACK with retransmit.
	synack := protocol.Header{
		ConnID: syn.ConnID,
		Flags:  protocol.FlagSYN | protocol.FlagACK,
	}
	rto := RTOInitial
	for attempt := 0; attempt <= MaxRetries; attempt++ {
		if err := conn.SendTo(synack, nil, peer); err != nil {
			return nil, fmt.Errorf("%w: send SYN-ACK: %v", ErrHandshakeFailed, err)
		}
		wait := capWait(rto, deadline)
		if wait <= 0 {
			break
		}
		h, _, err := recvMatching(conn, syn.ConnID, peer, wait)
		if errors.Is(err, transport.ErrTimeout) {
			rto = nextRTO(rto)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrHandshakeFailed, err)
		}
		// Pure ACK from same peer = handshake complete.
		if h.HasFlag(protocol.FlagACK) && !h.HasFlag(protocol.FlagSYN) {
			return &ServerSession{Conn: conn, Peer: peer, ConnID: syn.ConnID}, nil
		}
		// Anything else (e.g., retransmitted SYN if our SYN-ACK was lost)
		// triggers a SYN-ACK resend on the next loop iteration.
	}
	return nil, fmt.Errorf("%w: client never confirmed", ErrHandshakeFailed)
}

// waitForSYN blocks until a packet with the SYN flag (and not ACK) arrives
// or the deadline is hit. Other packets are silently dropped.
func waitForSYN(conn *transport.Conn, deadline time.Time) (protocol.Header, *net.UDPAddr, error) {
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return protocol.Header{}, nil, fmt.Errorf("%w: no SYN received", ErrHandshakeFailed)
		}
		h, _, src, err := conn.Recv(remaining)
		if errors.Is(err, transport.ErrTimeout) {
			return protocol.Header{}, nil, fmt.Errorf("%w: no SYN received", ErrHandshakeFailed)
		}
		if err != nil {
			if !isDecodeError(err) {
				return protocol.Header{}, nil, err
			}
			continue
		}
		if !h.HasFlag(protocol.FlagSYN) || h.HasFlag(protocol.FlagACK) {
			continue
		}
		return h, src, nil
	}
}

// recvMatching reads packets until one matches connID (and peer if non-nil),
// or the timeout elapses. Decode errors and unrelated packets are dropped.
// If peer is nil, only connID is checked (useful on a Dial-ed client conn).
// Returns the decoded header and its payload.
func recvMatching(conn *transport.Conn, connID uint32, peer *net.UDPAddr, timeout time.Duration) (protocol.Header, []byte, error) {
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return protocol.Header{}, nil, transport.ErrTimeout
		}
		h, payload, src, err := conn.Recv(remaining)
		if err != nil {
			if errors.Is(err, transport.ErrTimeout) {
				return protocol.Header{}, nil, err
			}
			// Only protocol decode errors are silently dropped.
			// Anything else (closed socket, OS error) surfaces immediately.
			if !isDecodeError(err) {
				return protocol.Header{}, nil, err
			}
			continue
		}
		if h.ConnID != connID {
			continue
		}
		if peer != nil && !udpAddrEqual(src, peer) {
			continue
		}
		return h, payload, nil
	}
}

// nextRTO returns the next retransmission timeout after exponential backoff.
func nextRTO(rto time.Duration) time.Duration {
	rto *= 2
	if rto > RTOMax {
		rto = RTOMax
	}
	return rto
}

// capWait returns the smaller of wait and the remaining time until deadline.
// Returns <= 0 if the deadline has passed.
func capWait(wait time.Duration, deadline time.Time) time.Duration {
	remaining := time.Until(deadline)
	if remaining < wait {
		return remaining
	}
	return wait
}

// newConnID generates a non-zero random uint32 using crypto/rand.
func newConnID() (uint32, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	id := binary.BigEndian.Uint32(b[:])
	if id == 0 {
		id = 1
	}
	return id, nil
}

// udpAddrEqual compares two UDP addresses by IP and port.
func udpAddrEqual(a, b *net.UDPAddr) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.IP.Equal(b.IP) && a.Port == b.Port
}

// isDecodeError reports whether err is one of the protocol-level decode
// errors that we treat as "silently drop and keep waiting".
func isDecodeError(err error) bool {
	return errors.Is(err, protocol.ErrChecksum) ||
		errors.Is(err, protocol.ErrBadLength) ||
		errors.Is(err, protocol.ErrTruncated)
}