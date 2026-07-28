package router

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"nexus/internal/handler"
	"nexus/internal/metrics"
	ownermw "nexus/internal/middleware"
)

func New(h *handler.ClipboardHandler, fh *handler.FileShareHandler, bh *handler.BookmarkHandler, ch *handler.CatalogHandler) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RedirectSlashes)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(metricsMiddleware)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"name": "nexus", "status":"ok"}`))
	})

	r.Handle("/metrics", promhttp.Handler())

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/files", func(r chi.Router) {
			// публичные по токену — без владельца, в этом весь смысл шаринга
			r.Get("/dl/{token}", fh.Download)
			r.Get("/preview/{token}", fh.Preview)

			r.Group(func(r chi.Router) {
				r.Use(ownermw.RequireOwner)
				r.Post("/", fh.Upload)
				r.Get("/", fh.List)
				r.Get("/{id}", fh.GetByID)
				r.Delete("/{id}", fh.Delete)
			})
		})

		r.Group(func(r chi.Router) {
			r.Use(ownermw.RequireOwner)

			r.Route("/clipboards", func(r chi.Router) {
				r.Post("/", h.Create)
				r.Get("/", h.List)
				r.Get("/{id}", h.GetByID)
				r.Put("/{id}", h.Update)
				r.Delete("/{id}", h.Delete)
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
	})

	return r
}

func metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)

		pattern := chi.RouteContext(r.Context()).RoutePattern()
		if pattern == "" {
			pattern = "unmatched"
		}
		metrics.HTTPRequestsTotal.WithLabelValues(r.Method, pattern, strconv.Itoa(ww.Status())).Inc()
	})
}
