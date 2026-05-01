package main

import (
	"log"
	"net/http"
	"strings"
	"time"

	"nexus/config"
	"nexus/internal/handler"
	"nexus/internal/repository/sqlite"
	"nexus/internal/repository/storage"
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

	localStorage, err := storage.NewLocalStorage(cfg.StorageDir)
	if err != nil {
		log.Fatalf("storage init: %v", err)
	}

	clipboardRepo := sqlite.NewClipboardRepo(db)
	clipboardService := service.NewClipboardService(clipboardRepo)
	clipboardHandler := handler.NewClipboardHandler(clipboardService)

	fileShareRepo := sqlite.NewFileShareRepo(db)
	fileShareService := service.NewFileShareService(fileShareRepo, localStorage)
	fileShareHandler := handler.NewFileShareHandler(fileShareService)

	r := router.New(clipboardHandler, fileShareHandler)

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	host := cfg.Addr
	if strings.HasPrefix(host, ":") {
		host = "localhost" + host
	}
	log.Printf("listening on http://%s", host)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}
