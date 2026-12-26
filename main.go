package main

import (
	"log"
	"net/http"
	"time"

	"github.com/parkan/go-hauk/api"
	"github.com/parkan/go-hauk/config"
	"github.com/parkan/go-hauk/store"
)

func main() {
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
