// Command notification_client is a general-purpose notification daemon.
// M1 skeleton: loads and validates the configuration, then exits.
// Polling and delivery are implemented in later milestones (M2-M4).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sh-sunfaded/notification_client/internal/config"
)

// Version is the release version of this Go rewrite (design decision 12).
const Version = "1.0.0"

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	defaultPath := filepath.Join(home, ".config", "notification_client", "config.json")
	cfgPath := flag.String("config", defaultPath, "path to the configuration JSON file")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config error:", err)
		os.Exit(1)
	}
	fmt.Printf("notification_client v%s (M1 skeleton): %d source(s), %d sink(s), state_file=%s",
		Version, len(cfg.Sources), len(cfg.Sinks), cfg.StateFile)
	fmt.Println()
}
