package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"nexus/internal/domain/music"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
	"nexus/pkg/validation"
)

type MusicHandler struct {
	svc music.Service
}

func NewMusicHandler(svc music.Service) *MusicHandler {
	return &MusicHandler{svc: svc}
}

// trackBody тело трека. Указатели различают «не передано» и «пусто»; у
// года, номера и длительности null осмыслен — «очистить».
type trackBody struct {
	Title       *string             `json:"title"`
	Artist      *string             `json:"artist"`
	Album       *string             `json:"album"`
	Links       *[]music.Link       `json:"links"`
	Lyrics      *string             `json:"lyrics"`
	Note        *string             `json:"note"`
	Favorite    *bool               `json:"favorite"`
	PlaylistIDs *[]music.PlaylistID `json:"playlist_ids"`
	Year        music.Nullable[int] `json:"year"`
	TrackNo     music.Nullable[int] `json:"track_no"`
	DurationMs  music.Nullable[int] `json:"duration_ms"`
}

type playlistBody struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Color       *string `json:"color"`
}

func (h *MusicHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter, err := music.ParseListFilter(q.Get("q"), q.Get("artist"), q.Get("album"),
		q.Get("favorite"), q.Get("has"), q.Get("sort"))
	if err != nil {
		musicError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	list, err := h.svc.List(r.Context(), ownerID, filter)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, list)
}

func (h *MusicHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body trackBody
	if err := decodeJSON(w, r, &body); err != nil {
		musicError(w, err)
		return
	}
	dto := music.CreateTrackDTO{
		Title:      deref(body.Title),
		Artist:     deref(body.Artist),
		Album:      deref(body.Album),
		Lyrics:     deref(body.Lyrics),
		Note:       deref(body.Note),
		Year:       body.Year.Value,
		TrackNo:    body.TrackNo.Value,
		DurationMs: body.DurationMs.Value,
	}
	if body.Links != nil {
		dto.Links = *body.Links
	}
	if body.Favorite != nil {
		dto.Favorite = *body.Favorite
	}
	if body.PlaylistIDs != nil {
		dto.PlaylistIDs = *body.PlaylistIDs
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.Create(r.Context(), ownerID, dto)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, t)
}

func (h *MusicHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := trackIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.Get(r.Context(), ownerID, id)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

func (h *MusicHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := trackIDParam(w, r)
	if !ok {
		return
	}
	var body trackBody
	if err := decodeJSON(w, r, &body); err != nil {
		musicError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.Update(r.Context(), ownerID, id, music.UpdateTrackDTO{
		Title:       body.Title,
		Artist:      body.Artist,
		Album:       body.Album,
		Links:       body.Links,
		Lyrics:      body.Lyrics,
		Note:        body.Note,
		Favorite:    body.Favorite,
		PlaylistIDs: body.PlaylistIDs,
		Year:        body.Year,
		TrackNo:     body.TrackNo,
		DurationMs:  body.DurationMs,
	})
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

func (h *MusicHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := trackIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		musicError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Played — плеер проиграл трек достаточно, чтобы это считалось
// прослушиванием.
func (h *MusicHandler) Played(w http.ResponseWriter, r *http.Request) {
	id, ok := trackIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.MarkPlayed(r.Context(), ownerID, id); err != nil {
		musicError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Файлы ───────────────────────────────────────────────────────────────────

// UploadAudio — multipart: file и необязательный duration_ms. Файл больше
// 32 МБ multipart кладет во временный файл, а не держит в памяти.
func (h *MusicHandler) UploadAudio(w http.ResponseWriter, r *http.Request) {
	id, ok := trackIDParam(w, r)
	if !ok {
		return
	}
	extendDeadlines(w)

	// сверх файла — запас на заголовки частей и duration_ms
	r.Body = http.MaxBytesReader(w, r.Body, music.MaxAudioBytes+1<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			musicError(w, music.ErrFileTooLarge)
			return
		}
		musicError(w, validation.New("file", "Ожидается аудиофайл в поле file (multipart/form-data)"))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		musicError(w, validation.New("file", "Выберите аудиофайл"))
		return
	}
	defer file.Close()

	up := music.Upload{Reader: file, Size: header.Size}
	if raw := r.FormValue("duration_ms"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			musicError(w, validation.New("duration_ms", "Ожидается целое число не меньше нуля"))
			return
		}
		up.DurationMs = &n
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.UploadAudio(r.Context(), ownerID, id, up)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

// UploadCover — байты картинки прямо в теле (JPEG или PNG), как у книги.
func (h *MusicHandler) UploadCover(w http.ResponseWriter, r *http.Request) {
	id, ok := trackIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.UploadCover(r.Context(), ownerID, id, r.Body)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

// Audio отдает файл с Range: <audio> перематывает запросами кусков, а не
// качает трек целиком. ?download=1 — скачать файлом. no-cache с ETag, как
// PDF книги: адрес постоянный, а файл можно заменить.
func (h *MusicHandler) Audio(w http.ResponseWriter, r *http.Request) {
	id, ok := trackIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	f, t, content, err := h.svc.OpenFile(r.Context(), ownerID, id, music.KindAudio)
	if err != nil {
		musicError(w, err)
		return
	}
	defer content.Close()
	extendDeadlines(w)

	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", disposition+"; "+encodeFilename(audioFileName(t, f.ContentType)))
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", strconv.Quote(string(f.ID)))
	http.ServeContent(w, r, "", f.CreatedAt, content)
}

// Cover отдает обложку. Клиент добавляет к адресу ?v=<id обложки>, и новая
// обложка — это новый адрес, поэтому кеш долгий и неизменяемый.
func (h *MusicHandler) Cover(w http.ResponseWriter, r *http.Request) {
	id, ok := trackIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	f, _, content, err := h.svc.OpenFile(r.Context(), ownerID, id, music.KindCover)
	if err != nil {
		musicError(w, err)
		return
	}
	defer content.Close()

	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", strconv.Quote(string(f.ID)))
	http.ServeContent(w, r, "", f.CreatedAt, content)
}

func (h *MusicHandler) DeleteAudio(w http.ResponseWriter, r *http.Request) {
	h.deleteFile(w, r, music.KindAudio)
}

func (h *MusicHandler) DeleteCover(w http.ResponseWriter, r *http.Request) {
	h.deleteFile(w, r, music.KindCover)
}

func (h *MusicHandler) deleteFile(w http.ResponseWriter, r *http.Request, kind music.FileKind) {
	id, ok := trackIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.DeleteFile(r.Context(), ownerID, id, kind)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

// Usage — место под файлы музыки.
func (h *MusicHandler) Usage(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	u, err := h.svc.Usage(r.Context(), ownerID)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, u)
}

// ── Плейлисты ───────────────────────────────────────────────────────────────

func (h *MusicHandler) ListPlaylists(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	list, err := h.svc.ListPlaylists(r.Context(), ownerID)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, list)
}

func (h *MusicHandler) GetPlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := playlistIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.GetPlaylist(r.Context(), ownerID, id)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

func (h *MusicHandler) CreatePlaylist(w http.ResponseWriter, r *http.Request) {
	var body playlistBody
	if err := decodeJSON(w, r, &body); err != nil {
		musicError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.CreatePlaylist(r.Context(), ownerID, music.CreatePlaylistDTO{
		Name:        deref(body.Name),
		Description: deref(body.Description),
		Color:       (*music.Color)(body.Color),
	})
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, p)
}

func (h *MusicHandler) UpdatePlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := playlistIDParam(w, r)
	if !ok {
		return
	}
	var body playlistBody
	if err := decodeJSON(w, r, &body); err != nil {
		musicError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.UpdatePlaylist(r.Context(), ownerID, id, music.UpdatePlaylistDTO{
		Name:        body.Name,
		Description: body.Description,
		Color:       (*music.Color)(body.Color),
	})
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

func (h *MusicHandler) DeletePlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := playlistIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeletePlaylist(r.Context(), ownerID, id); err != nil {
		musicError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *MusicHandler) AddToPlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := playlistIDParam(w, r)
	if !ok {
		return
	}
	var body struct {
		TrackIDs []music.TrackID `json:"track_ids"`
		Position *int            `json:"position"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		musicError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.AddToPlaylist(r.Context(), ownerID, id, music.AddTracksDTO{TrackIDs: body.TrackIDs, Position: body.Position})
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

// ReorderPlaylist — {"track_ids": [...]}: весь новый порядок целиком.
func (h *MusicHandler) ReorderPlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := playlistIDParam(w, r)
	if !ok {
		return
	}
	var body struct {
		TrackIDs []music.TrackID `json:"track_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		musicError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.ReorderPlaylist(r.Context(), ownerID, id, body.TrackIDs)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

func (h *MusicHandler) RemoveFromPlaylist(w http.ResponseWriter, r *http.Request) {
	id, ok := playlistIDParam(w, r)
	if !ok {
		return
	}
	trackID, ok := uuidParam[music.TrackID](w, r, "trackId")
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.RemoveFromPlaylist(r.Context(), ownerID, id, trackID)
	if err != nil {
		musicError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

// ── Общее ───────────────────────────────────────────────────────────────────

func trackIDParam(w http.ResponseWriter, r *http.Request) (music.TrackID, bool) {
	return uuidParam[music.TrackID](w, r, "id")
}

func playlistIDParam(w http.ResponseWriter, r *http.Request) (music.PlaylistID, bool) {
	return uuidParam[music.PlaylistID](w, r, "playlistId")
}

// audioFileName — «Исполнитель — Название.mp3» без символов, которые ломают
// имя файла на диске.
func audioFileName(t *music.Track, contentType string) string {
	name := t.Title
	if t.Artist != "" {
		name = t.Artist + " — " + t.Title
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 150 {
		name = string(runes[:150])
	}
	return strings.TrimSpace(name) + music.Extension(contentType)
}

func musicError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, music.ErrNotFound):
		writeNotFound(w, "Трек не найден")
	case errors.Is(err, music.ErrPlaylistNotFound):
		writeNotFound(w, "Плейлист не найден")
	case errors.Is(err, music.ErrFileNotFound):
		writeNotFound(w, "Файл не найден")
	case errors.Is(err, music.ErrPlaylistNameTaken):
		httputil.WriteValidationError(w, http.StatusConflict, httputil.CodeConflict,
			"Плейлист с таким названием уже есть",
			[]httputil.Violation{{Field: "name", Message: "Плейлист с таким названием уже есть"}})
	case errors.Is(err, music.ErrOrderMismatch):
		httputil.WriteError(w, http.StatusConflict, httputil.CodeConflict,
			"Плейлист изменился — обновите страницу")
	case errors.Is(err, music.ErrFileTooLarge):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, httputil.CodePayloadTooLarge,
			fmt.Sprintf("Аудиофайл больше %d МБ", music.MaxAudioBytes>>20))
	case errors.Is(err, music.ErrQuotaExceeded):
		httputil.WriteError(w, http.StatusRequestEntityTooLarge, httputil.CodeQuotaExceeded,
			"Место для музыки закончилось: удалите ненужные файлы")
	default:
		writeCommonError(w, err)
	}
}
