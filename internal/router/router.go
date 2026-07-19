package router

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"nexus/internal/handler"
)

func New(h *handler.ClipboardHandler, fh *handler.FileShareHandler, bh *handler.BookmarkHandler, ch *handler.CatalogHandler) *chi.Mux {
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
		r.Route("/catalogs", func(r chi.Router) {
			r.Post("/", ch.Create)
			r.Get("/", ch.ListByParent)
			r.Get("/{id}", ch.GetByID)
			r.Put("/{id}", ch.Update)
			r.Delete("/{id}", ch.Delete)
		})
		r.Route("/bookmarks", func(r chi.Router) {
			r.Route("/groups", func(r chi.Router) {
				r.Post("/", bh.CreateGroup)
				r.Get("/", bh.ListGroups)
				r.Get("/{id}", bh.GetGroupByID)
				r.Put("/{id}", bh.UpdateGroup)
				r.Delete("/{id}", bh.DeleteGroup)
			})
			r.Route("/tags", func(r chi.Router) {
				r.Post("/", bh.CreateTag)
				r.Get("/", bh.ListTags)
				r.Delete("/{id}", bh.DeleteTag)
			})
			r.Post("/", bh.Create)
			r.Get("/", bh.List)
			r.Get("/{id}", bh.GetByID)
			r.Put("/{id}", bh.Update)
			r.Delete("/{id}", bh.Delete)
		})
	})

	return r
}
