package main

import (
	"context"
	"fmt"
	"log"

	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/db"
)

func main() {
	cfgPath, err := config.ConfigPath()
	if err != nil {
		log.Fatalf("resolve config path: %v", err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	dbPath, err := config.DBPath()
	if err != nil {
		log.Fatalf("resolve db path: %v", err)
	}
	store, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer store.Close()

	items, err := store.ListMediaItems(context.Background())
	if err != nil {
		log.Fatalf("list media: %v", err)
	}

	fmt.Printf("ciel ready | config=%s | db=%s | theme=%s | tracks=%d\n",
		cfgPath, dbPath, cfg.Player.Theme, len(items))
}
