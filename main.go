// ipk-rdt: Reliable file transfer over UDP (IPK Project 2).

package main

import (
	"fmt"
	"os"

	"ipk-rdt/internal/cli"
)

func main() {
	cfg, err := cli.Parse(os.Args[1:], os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ipk-rdt: %s\n", err)
		fmt.Fprintln(os.Stderr, "use -h or --help for usage")
		os.Exit(1)
	}

	// -h / --help: write usage to stdout, exit 0.
	if cfg.Help {
		cli.PrintUsage(os.Stdout)
		os.Exit(0)
	}

	// Skeleton dispatch. Real protocol logic will be plugged in later.
	if cfg.ServerMode {
		fmt.Fprintf(os.Stderr,
			"server mode: would listen on %q port %d, output=%q, timeout=%ds (not implemented)\n",
			cfg.Address, cfg.Port, cfg.Output, cfg.Timeout)
	} else {
		fmt.Fprintf(os.Stderr,
			"client mode: would connect to %s:%d, input=%q, timeout=%ds (not implemented)\n",
			cfg.Address, cfg.Port, cfg.Input, cfg.Timeout)
	}
}
