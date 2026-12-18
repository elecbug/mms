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

	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/internal/transport"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if os.Getenv("K_SERVICE") == "" {
		if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
			return errors.New("unable to parse local .env")
		}
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	return serve(cfg)
}

func serve(cfg config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var db storage.DB
	var err error
	if cfg.backend == "firestore" {
		db, err = storage.OpenFirestore(ctx, cfg.project, cfg.database)
	} else {
		db, err = storage.OpenFile(cfg.path)
	}
	if err != nil {
		return err
	}
	defer db.Close()
	if cfg.server.Account.GoogleClientID == "" && cfg.server.Account.SignupMode != "closed" {
		log.Print("New accounts are disabled until MMS_GOOGLE_CLIENT_ID is set")
	}
	handler := transport.New(db, cfg.server)
	server := &http.Server{
		Addr: cfg.addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 20 * time.Second, IdleTimeout: 75 * time.Second, MaxHeaderBytes: 32 << 10,
	}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	log.Printf("MMS listening on %s (storage=%s)", cfg.addr, cfg.backend)
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		stop()
		shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		sockets := make(chan error, 1)
		go func() { sockets <- handler.Shutdown(shutdown) }()
		return errors.Join(server.Shutdown(shutdown), <-sockets)
	}
	return nil
}
