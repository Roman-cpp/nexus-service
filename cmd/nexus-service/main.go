package main

import (
	"log"
	"net/http"
	"shop/config"
	"shop/internal/handler"
	"shop/internal/repository/postgres"
	"shop/internal/router"
	"shop/internal/service"
	"time"
)

func main() {
	cfg := config.Load()

	db, err := postgres.NewDB(cfg.DatabaseURL)

	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer db.Close()

	productRepo := postgres.NewProductRepo(db)
	productService := service.NewProductService(productRepo)
	productHandler := handler.NewProductHandler(productService)

	r := router.NewRouter(productHandler)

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
