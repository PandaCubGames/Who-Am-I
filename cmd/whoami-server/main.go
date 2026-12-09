// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

// Command whoami-server is the network server for the "Who Am I?" party
// game. Clients of any kind connect over WebSocket at /ws and speak the
// versioned JSON protocol defined in internal/protocol.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/PandaCubGames/Who-Am-I/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "address to listen on")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("whoami-server %s listening on %s", server.Version, *addr)
	if err := server.New(*addr).Run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "whoami-server: %v\n", err)
		os.Exit(1)
	}
	log.Print("whoami-server: shut down")
}
