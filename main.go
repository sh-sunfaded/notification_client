// Command notification_client is a general-purpose notification daemon.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/sh-sunfaded/notification_client/internal/config"
	"github.com/sh-sunfaded/notification_client/internal/daemon"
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
	once := flag.Bool("once", false, "poll every source once, deliver, then exit")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "config error:", err)
		os.Exit(1)
	}
	logger := log.New(os.Stderr, "", log.LstdFlags)
	d, err := daemon.New(cfg, logger, *once)
	if err != nil {
		fmt.Fprintln(os.Stderr, "daemon setup error:", err)
		os.Exit(1)
	}
	logger.Printf("notification_client v%s: %d source(s), %d sink(s)", Version, len(cfg.Sources), len(cfg.Sinks))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := d.Run(ctx); err != nil {
		if errors.Is(err, daemon.ErrFatal) {
			// Fatal source error (401/403): the single notification has
			// already been sent. Exit 0 so systemd does not restart-loop.
			return
		}
		logger.Printf("daemon error: %v", err)
		os.Exit(1)
	}
}
