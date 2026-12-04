package main

import (
	"log"
	"net/http"

	"migajas/backend/config"
	"migajas/backend/database"
	"migajas/backend/server"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	db, err := database.New(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()
	log.Println("database ready:", cfg.DatabasePath)

	addr := ":" + cfg.Port
	log.Printf("migajas API listening on %s", addr)
	if err := http.ListenAndServe(addr, server.NewRouter(cfg, db)); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
