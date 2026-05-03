// Wiring of CLI configuration to the session layer for the two run modes.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"ipk-rdt/internal/cli"
	"ipk-rdt/internal/session"
	"ipk-rdt/internal/transport"
)

// runClient performs handshake and streams cfg.Input to the peer.
func runClient(ctx context.Context, cfg *cli.Config, timeout time.Duration) error {
	addr := net.JoinHostPort(cfg.Address, strconv.Itoa(cfg.Port))
	conn, err := transport.Dial(addr)
	if err != nil {
		return fmt.Errorf("dial %s: %w", addr, err)
	}
	defer conn.Close()
	closeOnSignal(ctx, conn)

	input, closeInput, err := openInput(cfg.Input)
	if err != nil {
		return err
	}
	defer closeInput()

	connID, err := session.ClientHandshake(conn, timeout)
	if err != nil {
		return fmt.Errorf("handshake: %w", err)
	}
	if err := session.Send(conn, connID, input, timeout); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	return nil
}

// runServer accepts one transfer and writes it to cfg.Output.
func runServer(ctx context.Context, cfg *cli.Config, timeout time.Duration) error {
	addr := net.JoinHostPort(cfg.Address, strconv.Itoa(cfg.Port))
	conn, err := transport.Listen(addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	defer conn.Close()
	closeOnSignal(ctx, conn)

	output, closeOutput, err := openOutput(cfg.Output)
	if err != nil {
		return err
	}
	defer closeOutput()

	sess, err := session.ServerHandshake(conn, timeout)
	if err != nil {
		return fmt.Errorf("handshake: %w", err)
	}
	if err := session.Receive(sess, output, timeout); err != nil {
		return fmt.Errorf("receive: %w", err)
	}
	return nil
}

// closeOnSignal closes conn when ctx is cancelled (SIGINT/SIGTERM),
// unblocking any pending Recv with an error.
func closeOnSignal(ctx context.Context, conn *transport.Conn) {
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
}

// openInput returns a Reader for the client's input plus a close func.
// Empty path or "-" means stdin (close is a no-op).
func openInput(path string) (io.Reader, func(), error) {
	if path == "" || path == "-" {
		return os.Stdin, func() {}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open input %s: %w", path, err)
	}
	return f, func() { _ = f.Close() }, nil
}

// openOutput returns a Writer for the server's output plus a close func.
// Empty path or "-" means stdout (close is a no-op).
func openOutput(path string) (io.Writer, func(), error) {
	if path == "" || path == "-" {
		return os.Stdout, func() {}, nil
	}
	f, err := os.Create(path)
	if err != nil {
		return nil, nil, fmt.Errorf("create output %s: %w", path, err)
	}
	return f, func() { _ = f.Close() }, nil
}
