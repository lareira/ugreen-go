// Command ugreen-mcp is the MCP server for the UGOS Pro API.
//
// It serves tools named ugreen_<domain>_<action> over streamable HTTP
// (default port 8080), configured via environment variables:
//
//	UGREEN_HOST       NAS host (required)
//	UGREEN_USER       NAS username (required)
//	UGREEN_PASSWORD   NAS password (required)
//	UGREEN_INSECURE   skip TLS certificate verification (default false)
//	UGREEN_MCP_TOKEN  optional bearer token for the MCP endpoint; empty = no auth
//	UGREEN_MCP_ADDR   listen address (default ":8080")
//
// The server logs in at startup — fail fast on bad credentials, and the
// client re-authenticates automatically when the session expires (issue
// #6). It is distributed as the Docker image ghcr.io/lareira/ugreen-mcp.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/system"
)

func main() {
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		log.Fatalf("ugreen-mcp: %v", err)
	}
	var opts []client.Option
	if cfg.Insecure {
		opts = append(opts, client.WithInsecureSkipVerify())
	}
	c, err := client.New(cfg.Host, opts...)
	if err != nil {
		log.Fatalf("ugreen-mcp: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if _, err := c.Login(ctx, cfg.User, cfg.Password); err != nil {
		log.Fatalf("ugreen-mcp: login: %s", client.ErrorString(err))
	}
	// The version contract warns, never fails: a NAS running a different
	// UGOS build still works, but the operator should know (issue #12).
	if w := system.CheckVersion(c.Session().SystemVersion); w != "" {
		log.Printf("ugreen-mcp: warning: %s", w)
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           newHandler(c, cfg.User, cfg.Password, cfg.Token),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	log.Printf("ugreen-mcp: serving on %s", cfg.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("ugreen-mcp: %v", err)
	}
}
