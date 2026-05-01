package session

import (
	"errors"
	"sync"
	"testing"
	"time"

	"ipk-rdt/internal/protocol"
	"ipk-rdt/internal/transport"
)

// Happy path: client and server both complete the 3-way handshake on
// loopback and agree on the same connID.
func TestHandshake_Success(t *testing.T) {
	srv, err := transport.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer srv.Close()

	cli, err := transport.Dial(srv.LocalAddr().String())
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer cli.Close()

	// Run server side in a goroutine.
	type result struct {
		sess *ServerSession
		err  error
	}
	done := make(chan result, 1)
	go func() {
		s, err := ServerHandshake(srv, 2*time.Second)
		done <- result{s, err}
	}()

	// Run client side on the test goroutine.
	connID, err := ClientHandshake(cli, 2*time.Second)
	if err != nil {
		t.Fatalf("client handshake: %v", err)
	}

	// Wait for server.
	r := <-done
	if r.err != nil {
		t.Fatalf("server handshake: %v", r.err)
	}

	if r.sess.ConnID != connID {
		t.Errorf("connID mismatch: client=%#x server=%#x", connID, r.sess.ConnID)
	}
	if connID == 0 {
		t.Error("connID must be non-zero")
	}
}

// If no server responds, client must fail with ErrHandshakeFailed within
// the session timeout, not block forever.
func TestHandshake_ClientTimeout(t *testing.T) {
	// Bind a server socket but never call ServerHandshake → no SYN-ACK is ever sent.
	srv, err := transport.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	cli, err := transport.Dial(srv.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()

	start := time.Now()
	_, err = ClientHandshake(cli, 300*time.Millisecond)
	elapsed := time.Since(start)

	if !errors.Is(err, ErrHandshakeFailed) {
		t.Errorf("got %v, want ErrHandshakeFailed", err)
	}
	if elapsed < 250*time.Millisecond || elapsed > 1*time.Second {
		t.Errorf("elapsed %v, expected ~300ms", elapsed)
	}
}

// If no client ever sends a SYN, server must time out cleanly.
func TestHandshake_ServerTimeout(t *testing.T) {
	srv, err := transport.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	start := time.Now()
	_, err = ServerHandshake(srv, 200*time.Millisecond)
	elapsed := time.Since(start)

	if !errors.Is(err, ErrHandshakeFailed) {
		t.Errorf("got %v, want ErrHandshakeFailed", err)
	}
	if elapsed < 150*time.Millisecond || elapsed > 1*time.Second {
		t.Errorf("elapsed %v, expected ~200ms", elapsed)
	}
}

// Server must ignore packets that do not match its locked connID/peer
// during phase 2. We simulate this by having a stray client send junk
// while the legitimate handshake is in progress.
func TestHandshake_IgnoresStranger(t *testing.T) {
	srv, err := transport.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	addr := srv.LocalAddr().String()

	cli, err := transport.Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()

	// A second, unrelated "client" that sends garbage SYN with bogus connID.
	stranger, err := transport.Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer stranger.Close()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		// Spam unrelated packets while handshake is happening.
		for i := 0; i < 5; i++ {
			_ = stranger.Send(unrelatedSYN(), nil)
			time.Sleep(20 * time.Millisecond)
		}
	}()

	type result struct {
		sess *ServerSession
		err  error
	}
	done := make(chan result, 1)
	go func() {
		s, err := ServerHandshake(srv, 2*time.Second)
		done <- result{s, err}
	}()

	// Real client handshake.
	connID, err := ClientHandshake(cli, 2*time.Second)
	if err != nil {
		t.Fatalf("legitimate client handshake: %v", err)
	}

	r := <-done
	wg.Wait()
	if r.err != nil {
		t.Fatalf("server handshake: %v", r.err)
	}
	if r.sess.ConnID != connID {
		t.Errorf("server locked onto wrong client: got %#x, want %#x",
			r.sess.ConnID, connID)
	}
}

// unrelatedSYN crafts a SYN with a fixed bogus connID for the stranger test.
func unrelatedSYN() protocol.Header {
	return protocol.Header{ConnID: 0xDEADBEEF, Flags: protocol.FlagSYN}
}