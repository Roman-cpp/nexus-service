package main

import (
	"log"
	"net/http"
	"time"

	"nexus/config"
	"nexus/internal/handler"
	"nexus/internal/repository/sqlite"
	"nexus/internal/router"
	"nexus/internal/service"
)

func main() {
	cfg := config.Load()

	db, err := sqlite.NewDB(cfg.DSN)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer db.Close()

	clipboardRepo := sqlite.NewClipboardRepo(db)
	clipboardService := service.NewClipboardService(clipboardRepo)
	clipboardHandler := handler.NewClipboardHandler(clipboardService)

	r := router.New(clipboardHandler)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	log.Printf("listening on %s", cfg.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}
