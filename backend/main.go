package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"keepcrumb/backend/config"
	"keepcrumb/backend/database"
	"keepcrumb/backend/server"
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
	if n, err := database.SweepOrphanAttachments(db, cfg.AttachmentsDir); err != nil {
		log.Printf("attachment sweep: %v", err)
	} else if n > 0 {
		log.Printf("removed %d orphan attachment files", n)
	}

	if cfg.WebDir != "" {
		if _, err := os.Stat(filepath.Join(cfg.WebDir, "index.html")); err != nil {
			log.Fatalf("WEB_DIR: %v", err)
		}
		log.Println("serving web frontend from", cfg.WebDir)
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.ListenAddr, cfg.Port),
		Handler:           server.NewRouter(cfg, db),
		ReadHeaderTimeout: 10 * time.Second, // slowloris
		ReadTimeout:       5 * time.Minute,  // large uploads on slow links
		WriteTimeout:      5 * time.Minute,  // large downloads
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if n, err := database.PurgeExpiredRefreshTokens(db); err != nil {
				log.Printf("purge refresh tokens: %v", err)
			} else if n > 0 {
				log.Printf("purged %d expired refresh tokens", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("keepcrumb listening on %s", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	case <-ctx.Done():
		log.Println("shutting down...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}
