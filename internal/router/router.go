package router

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"nexus/internal/handler"
)

func New(h *handler.ClipboardHandler, fh *handler.FileShareHandler) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RedirectSlashes)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)


	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"name": "nexus", "status":"ok"}`))
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/clipboards", func(r chi.Router) {
			r.Post("/", h.Create)
			r.Get("/", h.List)
			r.Get("/{id}", h.GetByID)
			r.Put("/{id}", h.Update)
			r.Delete("/{id}", h.Delete)
		})
		r.Route("/files", func(r chi.Router) {
			r.Post("/", fh.Upload)
			r.Get("/", fh.List)
			r.Get("/dl/{token}", fh.Download)
			r.Get("/{id}", fh.GetByID)
			r.Delete("/{id}", fh.Delete)
		})
	})

	return r
}
