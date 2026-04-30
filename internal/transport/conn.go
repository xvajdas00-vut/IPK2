// Package transport is a thin UDP layer on top of the protocol package.
// It sends/receives encoded packets and handles read deadlines.

package transport

import (
	"errors"
	"net"
	"time"

	"ipk-rdt/internal/protocol"
)

// ErrTimeout is returned by Recv when the read deadline expires.
var ErrTimeout = errors.New("recv timeout")

// Conn wraps a UDP socket. Use Listen for server, Dial for client.
type Conn struct {
	udp *net.UDPConn
}

// Listen binds a UDP socket on addr. Pass an empty string for ADDRESS
// to listen on all suitable local interfaces. Network is always "udp"
// so IPv4 and IPv6 are both accepted on dual-stack systems.
func Listen(addr string) (*Conn, error) {
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	c, err := net.ListenUDP("udp", ua)
	if err != nil {
		return nil, err
	}
	return &Conn{udp: c}, nil
}

// Dial creates a connected UDP socket to remote (host:port). Hostnames
// resolving to multiple addresses are tried in order by the resolver.
func Dial(remote string) (*Conn, error) {
	ua, err := net.ResolveUDPAddr("udp", remote)
	if err != nil {
		return nil, err
	}
	c, err := net.DialUDP("udp", nil, ua)
	if err != nil {
		return nil, err
	}
	return &Conn{udp: c}, nil
}

// Close closes the underlying socket.
func (c *Conn) Close() error { return c.udp.Close() }

// LocalAddr returns the bound local address.
func (c *Conn) LocalAddr() *net.UDPAddr {
	return c.udp.LocalAddr().(*net.UDPAddr)
}

// Send transmits an encoded packet to the connected peer.
// Only valid on a Conn created with Dial.
func (c *Conn) Send(h protocol.Header, payload []byte) error {
	buf, err := protocol.Encode(h, payload)
	if err != nil {
		return err
	}
	_, err = c.udp.Write(buf)
	return err
}

// SendTo transmits an encoded packet to a specific destination.
// Use this on a Conn created with Listen.
func (c *Conn) SendTo(h protocol.Header, payload []byte, dst *net.UDPAddr) error {
	buf, err := protocol.Encode(h, payload)
	if err != nil {
		return err
	}
	_, err = c.udp.WriteToUDP(buf, dst)
	return err
}

// Recv reads one packet, decodes it, and returns the parsed header,
// payload, and source address. If timeout > 0, the read is bounded by
// that duration and ErrTimeout is returned on expiry. Decoding errors
// (truncated, bad checksum, etc.) are propagated as-is.
func (c *Conn) Recv(timeout time.Duration) (protocol.Header, []byte, *net.UDPAddr, error) {
	if timeout > 0 {
		_ = c.udp.SetReadDeadline(time.Now().Add(timeout))
	} else {
		_ = c.udp.SetReadDeadline(time.Time{}) // no deadline
	}

	buf := make([]byte, protocol.MaxDatagram)
	n, src, err := c.udp.ReadFromUDP(buf)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return protocol.Header{}, nil, nil, ErrTimeout
		}
		return protocol.Header{}, nil, nil, err
	}
	h, payload, err := protocol.Decode(buf[:n])
	if err != nil {
		return protocol.Header{}, nil, src, err
	}
	// Copy payload out of the read buffer so the caller can keep it.
	out := make([]byte, len(payload))
	copy(out, payload)
	return h, out, src, nil
}