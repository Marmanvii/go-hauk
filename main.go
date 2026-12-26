package main

import (
	"encoding/base64"
	"log"
	"net/http"
	"os"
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

	cfg := config.Load()

	var st store.Store
	if cfg.RedisAddr == "" || cfg.RedisAddr == "memory" {
		mem := store.NewMemory()
		st = mem
		go func() {
			for range time.Tick(time.Minute) {
				mem.Sweep()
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

	srv := api.NewServer(cfg, st)

	log.Printf("starting hauk on %s", cfg.ListenAddr)
	if err := http.ListenAndServe(cfg.ListenAddr, srv); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
