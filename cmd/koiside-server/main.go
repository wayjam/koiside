package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"koiside/internal/server"
	"koiside/pkg/account"
	"koiside/pkg/installer"
)

func main() {
	addr := flag.String("addr", envOr("KOISIDE_SERVER_ADDR", "127.0.0.1:8080"),
		"listen address; use 0.0.0.0:8080 for LAN access")
	token := flag.String("token", os.Getenv("KOISIDE_SERVER_TOKEN"),
		"bearer token for API requests")
	recordsPath := flag.String("records", os.Getenv("KOISIDE_SERVER_RECORDS"), "path to KoiSide installed_records.json")
	sessionPath := flag.String("session-vault", os.Getenv("KOISIDE_SERVER_SESSION_VAULT"), "encrypted Apple developer session file")
	tlsCert := flag.String("tls-cert", os.Getenv("KOISIDE_SERVER_TLS_CERT"), "TLS certificate PEM")
	tlsKey := flag.String("tls-key", os.Getenv("KOISIDE_SERVER_TLS_KEY"), "TLS private key PEM")
	flag.Parse()
	if (*tlsCert == "") != (*tlsKey == "") {
		log.Fatal("-tls-cert and -tls-key must be used together")
	}
	if *sessionPath != "" && (*tlsCert == "" || *token == "") {
		log.Fatal("-session-vault requires TLS and an explicit server token")
	}

	if *token == "" {
		var raw [32]byte
		if _, err := rand.Read(raw[:]); err != nil {
			log.Fatal(err)
		}
		*token = hex.EncodeToString(raw[:])
		log.Printf("KOISIDE_SERVER_TOKEN is empty; generated token: %s", *token)
	}

	cfg := server.Config{Token: *token}
	if *recordsPath != "" {
		cfg.Records = installer.NewRecordStore(*recordsPath)
		if *sessionPath == "" {
			cfg.Accounts = account.NewLocalManager(nil)
		}
	}
	if *sessionPath != "" {
		vault, err := server.OpenSessionVault(*sessionPath, os.Getenv("KOISIDE_SERVER_SESSION_KEY"))
		if err != nil {
			log.Fatalf("open session vault: %v", err)
		}
		cfg.Vault = vault
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(cfg).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	log.Printf("koiside-server listening on %s", *addr)
	listen := srv.ListenAndServe
	if *tlsCert != "" {
		listen = func() error { return srv.ListenAndServeTLS(*tlsCert, *tlsKey) }
	}
	if err := listen(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
