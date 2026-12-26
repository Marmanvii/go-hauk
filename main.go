package main

import (
	"context"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/parkan/go-hauk/api"
	"github.com/parkan/go-hauk/config"
	"github.com/parkan/go-hauk/store"
)

func main() {
	// Allow passing the bcrypt hash base64-encoded (avoids compose $ pitfalls).
	if b64 := os.Getenv("HAUK_PASSWORD_HASH_B64"); b64 != "" {
		if raw, err := base64.StdEncoding.DecodeString(b64); err == nil {
			_ = os.Setenv("HAUK_PASSWORD_HASH", string(raw))
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()

	var st store.Store
	if cfg.RedisAddr == "" || cfg.RedisAddr == "memory" {
		mem := store.NewMemory()
		st = mem
		go func() {
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					mem.Sweep()
				case <-ctx.Done():
					return
				}
			}
		}()
		log.Printf("using in-memory store (active shares are lost on restart)")
	} else {
		redis, err := store.NewRedis(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisPrefix)
		if err != nil {
			log.Fatalf("failed to connect to redis: %v", err)
		}
		st = redis
	}

	handler := api.NewServer(cfg, st)
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown error: %v", err)
		}
	}()

	log.Printf("starting hauk on %s", cfg.ListenAddr)
	err := srv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
	// ListenAndServe returns ErrServerClosed as soon as Shutdown starts; wait
	// for in-flight requests to drain before the process exits.
	if errors.Is(err, http.ErrServerClosed) {
		<-shutdownDone
	}
}
