// Package cli handles command-line argument parsing for ipk-rdt.

package cli

import (
	"flag"
	"fmt"
	"io"
)

// Config holds the parsed command-line configuration.
type Config struct {
	ClientMode bool   // -c
	ServerMode bool   // -s
	Port       int    // -p
	Address    string // -a
	Input      string // -i
	Output     string // -o
	Timeout    int    // -w
	Help       bool   // -h or --help
}

// usageText is the help text printed by PrintUsage.
const usageText = `Usage:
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
  -h, --help    Show this help message and exit with status 0.`

// PrintUsage writes the help text followed by a newline to w.
// The caller (main) is responsible for choosing the destination
func PrintUsage(w io.Writer) {
	fmt.Fprintln(w, usageText)
}

// Parse parses the given argument slice (excluding the program name)
// and returns a populated Config.
func Parse(args []string, errOut io.Writer) (*Config, error) {
	cfg := &Config{}

	fs := flag.NewFlagSet("ipk-rdt", flag.ContinueOnError)
	fs.SetOutput(errOut)
	// Suppress flag's automatic usage dump on parse errors.
	fs.Usage = func() {}

	fs.BoolVar(&cfg.ClientMode, "c", false, "client mode")
	fs.BoolVar(&cfg.ServerMode, "s", false, "server mode")
	fs.IntVar(&cfg.Port, "p", 0, "UDP port")
	fs.StringVar(&cfg.Address, "a", "", "address / host")
	fs.StringVar(&cfg.Input, "i", "", "input file (client)")
	fs.StringVar(&cfg.Output, "o", "", "output file (server)")
	fs.IntVar(&cfg.Timeout, "w", 1, "inactivity timeout in seconds")
	fs.BoolVar(&cfg.Help, "h", false, "show help")
	fs.BoolVar(&cfg.Help, "help", false, "show help")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	// Help short-circuits all other validation.
	if cfg.Help {
		return cfg, nil
	}

	if err := validate(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// validate performs semantic checks on a parsed Config.
// It is split from Parse so it can be unit-tested independently.
func validate(cfg *Config) error {
	// Exactly one of -c / -s must be set.
	if cfg.ClientMode == cfg.ServerMode {
		return fmt.Errorf("exactly one of -c or -s must be specified")
	}
	// Port is mandatory and must be a valid UDP port.
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return fmt.Errorf("invalid or missing -p PORT (must be 1-65535)")
	}
	// In client mode -a HOST is mandatory.
	if cfg.ClientMode && cfg.Address == "" {
		return fmt.Errorf("client mode requires -a HOST")
	}
	// Timeout must be a positive integer.
	if cfg.Timeout <= 0 {
		return fmt.Errorf("-w TIMEOUT must be a positive integer")
	}
	return nil
}
