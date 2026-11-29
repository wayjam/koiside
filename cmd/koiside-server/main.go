package main

import (
	"context"
	"crypto/rand"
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
	flag.Parse()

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
		cfg.Accounts = account.NewLocalManager(nil)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(cfg).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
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
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
