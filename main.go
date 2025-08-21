package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"mcp-fetch/internal/server"
)

func main() {
	// Add flag for HTTP mode and port
	httpMode := flag.Bool("http", false, "Run MCP fetch server in HTTP mode")
	httpPort := flag.Int("port", 3000, "Port for HTTP server (default: 3000)")
	flag.Parse()

	// Create context that cancels on interrupt signals
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle interrupt signals gracefully
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		log.Println("Received interrupt signal, shutting down...")
		cancel()
	}()

	// Create and start the MCP server
	srv, err := server.New()
	if err != nil {
		log.Printf("Failed to create server: %v", err)
		return
	}

	if *httpMode {
		addr := fmt.Sprintf(":%d", *httpPort)
		log.Printf("Starting MCP Fetch HTTP Server on %s...", addr)
		if err := http.ListenAndServe(addr, srv); err != nil {
			log.Printf("HTTP Server error: %v", err)
		}
	} else {
		log.Println("Starting MCP Fetch Server (STDIO)...")
		if err := srv.Run(ctx); err != nil {
			log.Printf("Server error: %v", err)
		}
	}
}
