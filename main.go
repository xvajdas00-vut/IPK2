// ipk-rdt: Reliable file transfer over UDP (IPK Project 2).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ipk-rdt/internal/cli"
)

func main() {
	cfg, err := cli.Parse(os.Args[1:], os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ipk-rdt: %s\n", err)
		fmt.Fprintln(os.Stderr, "use -h or --help for usage")
		os.Exit(1)
	}
	if cfg.Help {
		cli.PrintUsage(os.Stdout)
		os.Exit(0)
	}

	// SIGINT / SIGTERM cancel the context. Background goroutines in
	// runClient / runServer use this to close the socket and unblock Recv.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	timeout := time.Duration(cfg.Timeout) * time.Second

	var runErr error
	if cfg.ServerMode {
		runErr = runServer(ctx, cfg, timeout)
	} else {
		runErr = runClient(ctx, cfg, timeout)
	}
	if runErr != nil {
		fmt.Fprintf(os.Stderr, "ipk-rdt: %s\n", runErr)
		os.Exit(1)
	}
}
