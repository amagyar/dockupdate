// dockupdate is a terminal UI for managing containers across Docker and
// Podman: compose-aware inventory, network browsing, and interactive
// updates with live progress.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/amagyar/dockupdate/internal/logfile"
	"github.com/amagyar/dockupdate/internal/tui"
)

// version is injected at link time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	var (
		socket      = flag.String("socket", "", "engine socket (e.g. unix:///var/run/docker.sock); overrides auto-detection")
		concurrency = flag.Int("concurrency", 3, "max concurrent updates")
		prune       = flag.Bool("prune", false, "remove old images after successful updates")
		logFile     = flag.String("log-file", "", "log file path (default: "+logfile.DefaultPath()+"; set to 'off' to disable)")
		showVersion = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println("dockupdate", version)
		return
	}
	if *concurrency < 1 {
		fmt.Fprintln(os.Stderr, "dockupdate: --concurrency must be >= 1")
		os.Exit(2)
	}

	logger, err := openLogger(*logFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dockupdate:", err)
		os.Exit(1)
	}
	defer func() { _ = logger.Close() }()

	err = tui.Run(tui.Options{
		Socket:      *socket,
		Concurrency: *concurrency,
		Prune:       *prune,
		Version:     version,
		Logger:      logger,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "dockupdate:", err)
		os.Exit(1)
	}
}

func openLogger(flagVal string) (*logfile.Logger, error) {
	switch strings.ToLower(strings.TrimSpace(flagVal)) {
	case "off", "none":
		return logfile.Nop(), nil
	case "":
		l, err := logfile.Open(logfile.DefaultPath())
		if err != nil {
			// Default cache dir may be read-only; degrade gracefully.
			return logfile.Nop(), nil
		}
		return l, nil
	default:
		return logfile.Open(flagVal)
	}
}
