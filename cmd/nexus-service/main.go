package main

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"nexus/config"
	"nexus/internal/handler"
	"nexus/internal/repository/postgres"
	"nexus/internal/repository/storage"
	"nexus/internal/router"
	"nexus/internal/service"
)

func main() {
	cfg := config.Load()

	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, cfg.DSN)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("db ping: %v", err)
	}

	fileStorage, err := storage.NewS3Storage(ctx, storage.S3Config{
		Endpoint:     cfg.S3Endpoint,
		Region:       cfg.S3Region,
		Bucket:       cfg.S3Bucket,
		AccessKey:    cfg.S3AccessKey,
		SecretKey:    cfg.S3SecretKey,
		UsePathStyle: cfg.S3UsePathStyle,
	})
	if err != nil {
		log.Fatalf("storage init: %v", err)
	}

	clipboardRepo := postgres.NewClipboardRepo(pool)
	clipboardService := service.NewClipboardService(clipboardRepo)
	clipboardHandler := handler.NewClipboardHandler(clipboardService)

	catalogRepo := postgres.NewCatalogRepo(pool)
	catalogService := service.NewCatalogService(catalogRepo, fileStorage)
	catalogHandler := handler.NewCatalogHandler(catalogService)

	fileShareRepo := postgres.NewFileShareRepo(pool)
	fileShareService := service.NewFileShareService(fileShareRepo, fileStorage, catalogRepo)
	fileShareHandler := handler.NewFileShareHandler(fileShareService)

	bookmarkRepo := postgres.NewBookmarkRepo(pool)
	bookmarkService := service.NewBookmarkService(bookmarkRepo)
	bookmarkHandler := handler.NewBookmarkHandler(bookmarkService)

	taskRepo := postgres.NewTaskRepo(pool)
	taskService := service.NewTaskService(taskRepo)
	taskHandler := handler.NewTaskHandler(taskService)

	noteRepo := postgres.NewNoteRepo(pool)
	noteService := service.NewNoteService(noteRepo)
	noteHandler := handler.NewNoteHandler(noteService)

	calendarRepo := postgres.NewCalendarRepo(pool)
	calendarService := service.NewCalendarService(calendarRepo)
	calendarHandler := handler.NewCalendarHandler(calendarService)

	r := router.New(
		clipboardHandler,
		fileShareHandler,
		bookmarkHandler,
		catalogHandler,
		taskHandler,
		noteHandler,
		calendarHandler,
	)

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
