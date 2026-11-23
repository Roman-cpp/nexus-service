package main

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"nexus/config"
	"nexus/internal/domain/push"
	"nexus/internal/handler"
	"nexus/internal/repository/postgres"
	"nexus/internal/repository/storage"
	"nexus/internal/router"
	"nexus/internal/service"
)

// reminderInterval — как часто воркер ищет наступившие напоминания. Минута
// точности для «за час» с запасом.
const reminderInterval = 30 * time.Second

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("config: %v", err)
	}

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

	eventRepo := postgres.NewEventRepo(pool)
	eventService := service.NewEventService(eventRepo, fileShareService, catalogService)
	eventHandler := handler.NewEventHandler(eventService)

	contactRepo := postgres.NewContactRepo(pool)
	companyRepo := postgres.NewCompanyRepo(pool)
	contactService := service.NewContactService(contactRepo, companyRepo, fileStorage)
	contactHandler := handler.NewContactHandler(contactService)
	companyService := service.NewCompanyService(companyRepo, contactRepo, fileStorage)
	companyHandler := handler.NewCompanyHandler(companyService)

	wikiService := service.NewWikiService(postgres.NewWikiRepo(pool), fileStorage, cfg.WikiAttachmentsQuota)
	wikiHandler := handler.NewWikiHandler(wikiService)

	projectService := service.NewProjectService(postgres.NewProjectRepo(pool))
	projectHandler := handler.NewProjectHandler(projectService)

	libraryService := service.NewLibraryService(postgres.NewLibraryRepo(pool), fileStorage, cfg.LibraryQuota)
	libraryHandler := handler.NewLibraryHandler(libraryService)

	musicService := service.NewMusicService(postgres.NewMusicRepo(pool), fileStorage, cfg.MusicQuota)
	musicHandler := handler.NewMusicHandler(musicService)

	movieHandler := handler.NewMovieHandler(service.NewMovieService(postgres.NewMovieRepo(pool), fileStorage))

	// Напоминания о мероприятиях — через Web Push. Без VAPID-ключей сервис
	// работает, просто уведомлений нет: и подписки, и воркер выключены.
	// sender — интерфейс, а не *WebPushSender: типизированный nil в
	// интерфейсе не равен nil, и выключенный push выглядел бы включенным.
	var pushSender push.Sender
	if cfg.PushEnabled() {
		pushSender = service.NewWebPushSender(cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDSubject)
	}
	pushService := service.NewPushService(postgres.NewPushRepo(pool), pushSender, cfg.VAPIDPublicKey)
	pushHandler := handler.NewPushHandler(pushService)
	if pushService.Enabled() {
		go service.NewReminderWorker(eventRepo, contactRepo, pushService, reminderInterval).Run(ctx)
		log.Printf("push notifications enabled")
	} else {
		log.Printf("push notifications disabled: VAPID keys are not set")
	}

	r := router.New(
		clipboardHandler,
		fileShareHandler,
		bookmarkHandler,
		catalogHandler,
		taskHandler,
		noteHandler,
		calendarHandler,
		eventHandler,
		pushHandler,
		contactHandler,
		companyHandler,
		wikiHandler,
		projectHandler,
		libraryHandler,
		musicHandler,
		movieHandler,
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
