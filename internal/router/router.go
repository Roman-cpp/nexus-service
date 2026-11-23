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

// Лимиты на модифицирующие запросы одного пользователя.
// У заметок он выше: фронт шлет PATCH с дебаунсом прямо во время набора текста.
const (
	taskWriteRateLimit     = 60
	noteWriteRateLimit     = 120
	calendarWriteRateLimit = 60
	// у мероприятий заметка сохраняется автосейвом, как у заметок
	eventWriteRateLimit   = 120
	pushTestRateLimit     = 10
	contactWriteRateLimit = 60
	companyWriteRateLimit = 60
	// правка вики — явное «Сохранить», а не автосейв, как у заметок
	wikiWriteRateLimit = 60
	// галочки в строках задач проекта щелкают подряд — как у задач
	projectWriteRateLimit = 60
	// заметка книги — автосейв, а читалка сохраняет страницу при листании
	libraryWriteRateLimit = 120
	// заметка и слова трека — автосейв, а «Нравится» щелкают подряд
	musicWriteRateLimit = 120
	// «Посмотрел» щелкают прямо в списке
	movieWriteRateLimit = 60
)

func New(
	h *handler.ClipboardHandler,
	fh *handler.FileShareHandler,
	bh *handler.BookmarkHandler,
	ch *handler.CatalogHandler,
	th *handler.TaskHandler,
	nh *handler.NoteHandler,
	cnh *handler.CalendarHandler,
	eh *handler.EventHandler,
	ph *handler.PushHandler,
	cth *handler.ContactHandler,
	coh *handler.CompanyHandler,
	wh *handler.WikiHandler,
	prh *handler.ProjectHandler,
	lh *handler.LibraryHandler,
	mh *handler.MusicHandler,
	mvh *handler.MovieHandler,
) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RedirectSlashes)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(metricsMiddleware)
	r.Use(ownermw.RequestID)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"name": "nexus", "status":"ok"}`))
	})

	r.Handle("/metrics", promhttp.Handler())

	r.Route("/api/v1", func(r chi.Router) {
		// Публичный доступ по токену вынесен под отдельный префикс, а не
		// вложен в /notes: на гейтвее это одна локация-исключение мимо
		// auth_request на весь сервис вместо исключения на каждый ресурс,
		// и видно сразу, что все под /public отдается без сессии.
		// RateLimitByOwner сюда вешать нельзя — он берет ключ из контекста,
		// у анонима тот пустой, и все получатели легли бы в одно ведро;
		// анонимный трафик ограничивает gateway.
		r.Get("/public/notes/{token}", nh.GetPublic)

		r.Route("/files", func(r chi.Router) {
			// публичные по токену — без владельца, в этом весь смысл шаринга
			r.Get("/dl/{token}", fh.Download)
			r.Get("/preview/{token}", fh.Preview)

			r.Group(func(r chi.Router) {
				r.Use(ownermw.RequireOwner)
				r.Post("/", fh.Upload)
				r.Get("/", fh.List)
				r.Get("/archive", fh.DownloadAll)
				r.Get("/{id}", fh.GetByID)
				r.Patch("/{id}", fh.Update)
				// замена содержимого на месте: PATCH выше меняет только имя
				// и каталог, а тут в теле едут сами байты файла
				r.Put("/{id}/content", fh.UpdateContent)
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
			r.Route("/tasks", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(taskWriteRateLimit))
				r.Post("/", th.Create)
				r.Get("/", th.List)
				r.Get("/{id}", th.GetByID)
				r.Patch("/{id}", th.Update)
				r.Delete("/{id}", th.Delete)
			})
			r.Route("/notes", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(noteWriteRateLimit))
				r.Post("/", nh.Create)
				r.Get("/", nh.List)
				r.Get("/{id}", nh.GetByID)
				r.Patch("/{id}", nh.Update)
				r.Delete("/{id}", nh.Delete)
				r.Post("/{id}/share", nh.Share)
				r.Delete("/{id}/share", nh.Unshare)
			})
			r.Route("/events", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(eventWriteRateLimit))
				r.Post("/", eh.Create)
				r.Get("/", eh.List)
				r.Get("/{id}", eh.GetByID)
				r.Patch("/{id}", eh.Update)
				r.Delete("/{id}", eh.Delete)
				// новый файл — загрузка в папку мероприятия; PUT по id —
				// прикрепить уже лежащий в «Диске»
				r.Post("/{id}/files", eh.UploadFile)
				r.Put("/{id}/files/{fileId}", eh.AttachFile)
				r.Delete("/{id}/files/{fileId}", eh.DetachFile)
			})
			r.Route("/contacts", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(contactWriteRateLimit))
				r.Post("/", cth.Create)
				r.Get("/", cth.List)
				// статические пути раньше /{id}: chi и так их предпочтет, но
				// читать так проще
				r.Get("/tags", cth.Tags)
				r.Get("/birthdays", cth.Birthdays)
				// книга файлом vCard: выгрузить целиком и заменить из файла
				r.Get("/export", cth.Export)
				r.Post("/import", cth.Import)
				r.Get("/{id}", cth.GetByID)
				r.Put("/{id}", cth.Replace)
				r.Delete("/{id}", cth.Delete)
				r.Get("/{id}/photo", cth.Photo)
				r.Put("/{id}/photo", cth.SetPhoto)
				r.Delete("/{id}/photo", cth.DeletePhoto)
			})
			r.Route("/companies", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(companyWriteRateLimit))
				r.Post("/", coh.Create)
				r.Get("/", coh.List)
				r.Get("/tags", coh.Tags)
				r.Get("/{id}", coh.GetByID)
				r.Put("/{id}", coh.Replace)
				r.Delete("/{id}", coh.Delete)
				r.Get("/{id}/logo", coh.Logo)
				r.Put("/{id}/logo", coh.SetLogo)
				r.Delete("/{id}/logo", coh.DeleteLogo)
				r.Get("/{id}/interactions", coh.ListInteractions)
				r.Post("/{id}/interactions", coh.AddInteraction)
				r.Put("/{id}/interactions/{interactionId}", coh.ReplaceInteraction)
				r.Delete("/{id}/interactions/{interactionId}", coh.DeleteInteraction)
			})
			r.Route("/wikis", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(wikiWriteRateLimit))
				r.Get("/", wh.ListWikis)
				r.Post("/", wh.CreateWiki)
				// все вики разом — статический путь раньше /{wikiId}
				r.Get("/archive", wh.AllArchive)
				r.Post("/import", wh.Import)
				// квота — одна на все вики пользователя
				r.Get("/attachments/quota", wh.AttachmentsQuota)
				r.Route("/{wikiId}", func(r chi.Router) {
					r.Get("/", wh.GetWiki)
					r.Patch("/", wh.UpdateWiki)
					r.Delete("/", wh.DeleteWiki)
					r.Get("/tree", wh.Tree)
					r.Get("/archive", wh.Archive)
					r.Post("/pages", wh.Create)
					r.Get("/pages/{id}", wh.GetByID)
					r.Patch("/pages/{id}", wh.Update)
					r.Patch("/pages/{id}/move", wh.Move)
					r.Delete("/pages/{id}", wh.Delete)
					r.Get("/attachments", wh.ListAttachments)
					r.Post("/attachments", wh.UploadAttachment)
					r.Get("/attachments/{attachmentId}", wh.Attachment)
					r.Patch("/attachments/{attachmentId}", wh.RenameAttachment)
					r.Delete("/attachments/{attachmentId}", wh.DeleteAttachment)
					r.Get("/attachments/{attachmentId}/usage", wh.AttachmentUsage)
				})
			})
			r.Route("/projects", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(projectWriteRateLimit))
				r.Get("/", prh.List)
				r.Post("/", prh.Create)
				r.Route("/{id}", func(r chi.Router) {
					r.Get("/", prh.Get)
					r.Patch("/", prh.Update)
					r.Delete("/", prh.Delete)
					r.Get("/topics", prh.ListTopics)
					r.Post("/topics", prh.CreateTopic)
					r.Patch("/topics/{topicId}", prh.UpdateTopic)
					r.Patch("/topics/{topicId}/move", prh.MoveTopic)
					r.Delete("/topics/{topicId}", prh.DeleteTopic)
					r.Get("/tasks", prh.ListTasks)
					r.Post("/tasks", prh.CreateTask)
					r.Get("/tasks/{taskId}", prh.GetTask)
					r.Patch("/tasks/{taskId}", prh.UpdateTask)
					r.Patch("/tasks/{taskId}/move", prh.MoveTask)
					r.Delete("/tasks/{taskId}", prh.DeleteTask)
				})
			})
			r.Route("/library", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(libraryWriteRateLimit))
				r.Get("/usage", lh.Usage)
				r.Get("/shelves", lh.ListShelves)
				r.Post("/shelves", lh.CreateShelf)
				r.Patch("/shelves/{shelfId}", lh.UpdateShelf)
				r.Delete("/shelves/{shelfId}", lh.DeleteShelf)
				r.Get("/books", lh.List)
				r.Post("/books", lh.Create)
				r.Route("/books/{id}", func(r chi.Router) {
					r.Get("/", lh.Get)
					r.Patch("/", lh.Update)
					r.Delete("/", lh.Delete)
					r.Put("/progress", lh.SaveProgress)
					r.Get("/file", lh.PDF)
					r.Put("/file", lh.UploadPDF)
					r.Delete("/file", lh.DeletePDF)
					r.Get("/cover", lh.Cover)
					r.Put("/cover", lh.UploadCover)
					r.Delete("/cover", lh.DeleteCover)
					r.Get("/marks", lh.ListMarks)
					r.Post("/marks", lh.CreateMark)
					r.Patch("/marks/{markId}", lh.UpdateMark)
					r.Delete("/marks/{markId}", lh.DeleteMark)
				})
			})
			r.Route("/music", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(musicWriteRateLimit))
				r.Get("/usage", mh.Usage)
				r.Get("/playlists", mh.ListPlaylists)
				r.Post("/playlists", mh.CreatePlaylist)
				r.Route("/playlists/{playlistId}", func(r chi.Router) {
					r.Get("/", mh.GetPlaylist)
					r.Patch("/", mh.UpdatePlaylist)
					r.Delete("/", mh.DeletePlaylist)
					r.Post("/tracks", mh.AddToPlaylist)
					r.Put("/order", mh.ReorderPlaylist)
					r.Delete("/tracks/{trackId}", mh.RemoveFromPlaylist)
				})
				r.Get("/tracks", mh.List)
				r.Post("/tracks", mh.Create)
				r.Route("/tracks/{id}", func(r chi.Router) {
					r.Get("/", mh.Get)
					r.Patch("/", mh.Update)
					r.Delete("/", mh.Delete)
					r.Post("/played", mh.Played)
					r.Get("/file", mh.Audio)
					r.Put("/file", mh.UploadAudio)
					r.Delete("/file", mh.DeleteAudio)
					r.Get("/cover", mh.Cover)
					r.Put("/cover", mh.UploadCover)
					r.Delete("/cover", mh.DeleteCover)
				})
			})
			r.Route("/movies", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(movieWriteRateLimit))
				r.Get("/", mvh.List)
				r.Post("/", mvh.Create)
				r.Get("/{id}", mvh.Get)
				r.Patch("/{id}", mvh.Update)
				r.Delete("/{id}", mvh.Delete)
				r.Get("/{id}/poster", mvh.Poster)
				r.Put("/{id}/poster", mvh.SetPoster)
				r.Delete("/{id}/poster", mvh.DeletePoster)
			})
			r.Route("/push", func(r chi.Router) {
				r.Get("/config", ph.Config)
				r.Put("/subscriptions", ph.Subscribe)
				r.Delete("/subscriptions", ph.Unsubscribe)
				// пробная рассылка — тоже запись по смыслу, и спамить ей
				// свои же устройства незачем
				r.With(ownermw.RateLimitByOwner(pushTestRateLimit)).Post("/test", ph.Test)
			})
			// вложенный префикс: рядом позже встанут другие календарные
			// сущности (/calendar/events) без конфликта имен
			r.Route("/calendar/notes", func(r chi.Router) {
				r.Use(ownermw.RateLimitByOwner(calendarWriteRateLimit))
				r.Get("/", cnh.List)
				r.Get("/{date}", cnh.GetByDate)
				r.Put("/{date}", cnh.Upsert)
				r.Delete("/{date}", cnh.Delete)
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
