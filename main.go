// ipk-rdt: Reliable file transfer over UDP (IPK Project 2).

package main

import (
	"flag"
	"fmt"
	"os"
)

// config holds the parsed command-line configuration.
type config struct {
	clientMode bool   // -c
	serverMode bool   // -s
	port       int    // -p
	address    string // -a
	input      string // -i
	output     string // -o
	timeout    int    // -w
}

// printUsage writes the programs help text to stdout.
func printUsage() {
	fmt.Println(`Usage:
  ipk-rdt -s -p PORT [-a ADDRESS] [-o OUTPUT] [-w TIMEOUT] [-h | --help]
  ipk-rdt -c -a HOST -p PORT [-i INPUT] [-w TIMEOUT] [-h | --help]

Modes:
  -s            Run in server (receiver) mode.
  -c            Run in client (sender) mode.
                Exactly one of -c or -s must be specified.

Options:
  -p PORT       UDP port number (1-65535).
  -a ADDRESS    Server: local bind address. If omitted, the server
                listens on all suitable local addresses.
                Client: destination hostname or IPv4/IPv6 address.
  -i INPUT      Client: input file to send. Use '-' or omit for stdin.
  -o OUTPUT     Server: output file to write. Use '-' or omit for stdout.
  -w TIMEOUT    Inactivity timeout in whole seconds. Default is 1.
  -h, --help    Show this help message and exit with status 0.`)
}

// parseArgs parses os.Args[1:] and returns a populated config.
// On invalid input it returns a descriptive error.
// On -h / --help it prints usage and exits the process with code 0.
func parseArgs() (*config, error) {
	cfg := &config{}

	// Use a custom FlagSet so we control error handling and output.
	fs := flag.NewFlagSet("ipk-rdt", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	// Suppress flag's default usage dump; we print our own help.
	fs.Usage = func() {}

	var help bool
	fs.BoolVar(&cfg.clientMode, "c", false, "client mode")
	fs.BoolVar(&cfg.serverMode, "s", false, "server mode")
	fs.IntVar(&cfg.port, "p", 0, "UDP port")
	fs.StringVar(&cfg.address, "a", "", "address / host")
	fs.StringVar(&cfg.input, "i", "", "input file (client)")
	fs.StringVar(&cfg.output, "o", "", "output file (server)")
	fs.IntVar(&cfg.timeout, "w", 1, "inactivity timeout in seconds")
	fs.BoolVar(&help, "h", false, "show help")
	fs.BoolVar(&help, "help", false, "show help")

	if err := fs.Parse(os.Args[1:]); err != nil {
		return nil, err
	}

	// Help short-circuits all other validation.
	if help {
		printUsage()
		os.Exit(0)
	}

	// Exactly one of -c / -s must be set.
	if cfg.clientMode == cfg.serverMode {
		return nil, fmt.Errorf("exactly one of -c or -s must be specified")
	}
	// Port is mandatory and must be a valid UDP port.
	if cfg.port <= 0 || cfg.port > 65535 {
		return nil, fmt.Errorf("invalid or missing -p PORT (must be 1-65535)")
	}
	// In client mode -a HOST is mandatory.
	if cfg.clientMode && cfg.address == "" {
		return nil, fmt.Errorf("client mode requires -a HOST")
	}
	// Timeout must be a positive integer.
	if cfg.timeout <= 0 {
		return nil, fmt.Errorf("-w TIMEOUT must be a positive integer")
	}
	// Client must not use -o, server must not use -i. We do not enforce
	// this strictly here because the assignment allows extra options;
	// however we ignore them in the wrong mode at runtime.

	return cfg, nil
}

func main() {
	cfg, err := parseArgs()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ipk-rdt: %s\n", err)
		fmt.Fprintln(os.Stderr, "use -h or --help for usage")
		os.Exit(1)
	}

	// Skeleton dispatch. Real protocol logic will be plugged in later.
	if cfg.serverMode {
		fmt.Fprintf(os.Stderr,
			"server mode: would listen on %q port %d, output=%q, timeout=%ds (not implemented)\n",
			cfg.address, cfg.port, cfg.output, cfg.timeout)
	} else {
		fmt.Fprintf(os.Stderr,
			"client mode: would connect to %s:%d, input=%q, timeout=%ds (not implemented)\n",
			cfg.address, cfg.port, cfg.input, cfg.timeout)
	}
}
