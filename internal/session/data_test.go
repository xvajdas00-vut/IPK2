package session

import (
	"bytes"
	"crypto/rand"
	"testing"
	"time"

	"ipk-rdt/internal/transport"
)

// transferOnce runs handshake → data → teardown end-to-end on loopback
// and returns whatever the receiver wrote.
func transferOnce(t *testing.T, input []byte) []byte {
	t.Helper()
	srv, err := transport.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cli, err := transport.Dial(srv.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}

	type recvResult struct {
		out []byte
		err error
	}
	done := make(chan recvResult, 1)
	go func() {
		sess, err := ServerHandshake(srv, 5*time.Second)
		if err != nil {
			done <- recvResult{nil, err}
			return
		}
		var out bytes.Buffer
		err = Receive(sess, &out, 5*time.Second)
		done <- recvResult{out.Bytes(), err}
	}()

	connID, err := ClientHandshake(cli, 5*time.Second)
	if err != nil {
		t.Fatalf("client handshake: %v", err)
	}
	if err := Send(cli, connID, bytes.NewReader(input), 5*time.Second); err != nil {
		t.Fatalf("Send: %v", err)
	}
	cli.Close()

	r := <-done
	srv.Close()
	if r.err != nil {
		t.Fatalf("Receive: %v", r.err)
	}
	return r.out
}

// Small payload that fits in one segment.
func TestTransfer_SmallPayload(t *testing.T) {
	input := []byte("hello, world!")
	got := transferOnce(t, input)
	if !bytes.Equal(got, input) {
		t.Errorf("got %q, want %q", got, input)
	}
}

// Many segments — exercises the sliding window.
func TestTransfer_MultipleSegments(t *testing.T) {
	// 50 KB ~= 43 full segments, well above WindowSize=16.
	input := make([]byte, 50*1024)
	if _, err := rand.Read(input); err != nil {
		t.Fatal(err)
	}
	got := transferOnce(t, input)
	if !bytes.Equal(got, input) {
		t.Errorf("size mismatch: got %d, want %d", len(got), len(input))
	}
}

// Empty input must still complete cleanly (handshake → FIN → done).
func TestTransfer_EmptyInput(t *testing.T) {
	got := transferOnce(t, nil)
	if len(got) != 0 {
		t.Errorf("got %d bytes, want 0", len(got))
	}
}