package transport

import (
	"errors"
	"net"
	"testing"
	"time"

	"ipk-rdt/internal/protocol"
)

// Full client-server ping-pong over loopback.
func TestLoopback_Handshake(t *testing.T) {
	srv, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer srv.Close()

	cli, err := Dial(srv.LocalAddr().String())
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer cli.Close()

	// Client sends SYN.
	syn := protocol.Header{ConnID: 0xABCD1234, Seq: 0, Flags: protocol.FlagSYN}
	if err := cli.Send(syn, nil); err != nil {
		t.Fatalf("client Send: %v", err)
	}

	// Server receives.
	got, payload, src, err := srv.Recv(time.Second)
	if err != nil {
		t.Fatalf("server Recv: %v", err)
	}
	if got != syn {
		t.Errorf("server got header %+v, want %+v", got, syn)
	}
	if len(payload) != 0 {
		t.Errorf("server got payload %q, want empty", payload)
	}

	// Server replies SYN-ACK.
	synack := protocol.Header{ConnID: syn.ConnID, Ack: 1, Flags: protocol.FlagSYN | protocol.FlagACK}
	if err := srv.SendTo(synack, nil, src); err != nil {
		t.Fatalf("server SendTo: %v", err)
	}

	// Client receives.
	got, _, _, err = cli.Recv(time.Second)
	if err != nil {
		t.Fatalf("client Recv: %v", err)
	}
	if got != synack {
		t.Errorf("client got header %+v, want %+v", got, synack)
	}
}

// Recv must return ErrTimeout when nothing arrives in time.
func TestRecv_Timeout(t *testing.T) {
	srv, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	start := time.Now()
	_, _, _, err = srv.Recv(50 * time.Millisecond)
	elapsed := time.Since(start)

	if !errors.Is(err, ErrTimeout) {
		t.Errorf("got %v, want ErrTimeout", err)
	}
	if elapsed < 40*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Errorf("elapsed = %v, expected ~50ms", elapsed)
	}
}

// A garbage UDP datagram from outside our protocol must surface a Decode error.
func TestRecv_BadPacket(t *testing.T) {
	srv, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Use a raw UDP socket to send invalid bytes.
	raw, err := net.DialUDP("udp", nil, srv.LocalAddr())
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Write([]byte("not a valid ipk-rdt packet")); err != nil {
		t.Fatal(err)
	}

	_, _, _, err = srv.Recv(time.Second)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	// Could be ErrChecksum or ErrBadLength depending on bytes; either is fine.
	if errors.Is(err, ErrTimeout) {
		t.Errorf("got timeout, expected decode error")
	}
}