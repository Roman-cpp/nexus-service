package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/wiki"
	ownermw "nexus/internal/middleware"
	"nexus/internal/service"
	"nexus/pkg/httputil"
	"nexus/pkg/validation"
)

type WikiHandler struct {
	svc wiki.Service
}

func NewWikiHandler(svc wiki.Service) *WikiHandler {
	return &WikiHandler{svc: svc}
}

func (h *WikiHandler) ListWikis(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	wikis, err := h.svc.ListWikis(r.Context(), ownerID)
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, wikis)
}

func (h *WikiHandler) CreateWiki(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		wikiError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	wk, err := h.svc.CreateWiki(r.Context(), ownerID, wiki.WikiDTO{Name: body.Name, Description: body.Description})
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, wk)
}

func (h *WikiHandler) GetWiki(w http.ResponseWriter, r *http.Request) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	wk, err := h.svc.GetWiki(r.Context(), ownerID, wikiID)
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, wk)
}

func (h *WikiHandler) UpdateWiki(w http.ResponseWriter, r *http.Request) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		wikiError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	wk, err := h.svc.UpdateWiki(r.Context(), ownerID, wikiID, wiki.WikiUpdateDTO{Name: body.Name, Description: body.Description})
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, wk)
}

func (h *WikiHandler) DeleteWiki(w http.ResponseWriter, r *http.Request) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeleteWiki(r.Context(), ownerID, wikiID); err != nil {
		wikiError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *WikiHandler) Tree(w http.ResponseWriter, r *http.Request) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	nodes, err := h.svc.Tree(r.Context(), ownerID, wikiID)
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, nodes)
}

func (h *WikiHandler) Create(w http.ResponseWriter, r *http.Request) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return
	}
	var body struct {
		ParentID *string `json:"parent_id"`
		Title    string  `json:"title"`
		Content  string  `json:"content"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		wikiError(w, err)
		return
	}
	parentID, err := wikiParentParam(body.ParentID)
	if err != nil {
		wikiError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.Create(r.Context(), ownerID, wikiID, wiki.CreateDTO{
		ParentID: parentID,
		Title:    body.Title,
		Content:  body.Content,
	})
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, p)
}

func (h *WikiHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	wikiID, id, ok := wikiPageID(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.GetByID(r.Context(), ownerID, wikiID, id)
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

func (h *WikiHandler) Update(w http.ResponseWriter, r *http.Request) {
	wikiID, id, ok := wikiPageID(w, r)
	if !ok {
		return
	}
	var body struct {
		Version int     `json:"version"`
		Title   *string `json:"title"`
		Content *string `json:"content"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		wikiError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.Update(r.Context(), ownerID, wikiID, id, wiki.UpdateDTO{
		Version: body.Version,
		Title:   body.Title,
		Content: body.Content,
	})
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

// Move: parent_id обязателен явно — null значит корень. Отсутствующее поле
// не трактуется как «оставить на месте»: место страницы целиком задает тело,
// и случайно уронить страницу в корень, забыв поле, нельзя.
func (h *WikiHandler) Move(w http.ResponseWriter, r *http.Request) {
	wikiID, id, ok := wikiPageID(w, r)
	if !ok {
		return
	}
	var body struct {
		ParentID json.RawMessage `json:"parent_id"`
		Position *int            `json:"position"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		wikiError(w, err)
		return
	}

	var errs validation.Errors
	var parentID *wiki.PageID
	switch {
	case len(body.ParentID) == 0:
		errs = append(errs, validation.New("parent_id", "Укажите родителя или null для корня")...)
	case string(body.ParentID) != "null":
		var raw string
		if err := json.Unmarshal(body.ParentID, &raw); err != nil {
			errs = append(errs, validation.New("parent_id", "Ожидается id страницы или null")...)
			break
		}
		id, err := wikiParentParam(&raw)
		if err != nil {
			errs = append(errs, validation.New("parent_id", "Ожидается id страницы или null")...)
		}
		parentID = id
	}
	if body.Position == nil {
		errs = append(errs, validation.New("position", "Укажите позицию среди соседей")...)
	}
	if len(errs) > 0 {
		wikiError(w, errs)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.Move(r.Context(), ownerID, wikiID, id, wiki.MoveDTO{ParentID: parentID, Position: *body.Position})
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

func (h *WikiHandler) Delete(w http.ResponseWriter, r *http.Request) {
	wikiID, id, ok := wikiPageID(w, r)
	if !ok {
		return
	}
	recursive := r.URL.Query().Get("recursive") == "true"

	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, wikiID, id, recursive); err != nil {
		wikiError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Archive отдает одну вики ZIP-архивом хранилища Obsidian. Как и архив
// «Диска», собирается потоком прямо в ответ, поэтому без Content-Length.
func (h *WikiHandler) Archive(w http.ResponseWriter, r *http.Request) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	// название вики нужно для имени файла — и заодно проверяет, что она есть,
	// пока ответ ещё можно отдать JSON-ошибкой
	wk, err := h.svc.GetWiki(r.Context(), ownerID, wikiID)
	if err != nil {
		wikiError(w, err)
		return
	}
	writeZip(w, fmt.Sprintf("%s-%s.zip", wk.Name, time.Now().Format("2006-01-02")),
		func(tw *trackingWriter) error { return h.svc.WriteArchive(r.Context(), ownerID, wikiID, tw) })
}

// AllArchive — все вики разом, папка на вики.
func (h *WikiHandler) AllArchive(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	writeZip(w, fmt.Sprintf("wiki-%s.zip", time.Now().Format("2006-01-02")),
		func(tw *trackingWriter) error { return h.svc.WriteAllArchive(r.Context(), ownerID, tw) })
}

// Import создает вики из ZIP-архива: multipart, поле file — архив, name —
// название вики (необязательно).
func (h *WikiHandler) Import(w http.ResponseWriter, r *http.Request) {
	// Архив до 64 МБ по медленному каналу и тысячи страниц в базе не
	// укладываются в общие 15 секунд сервера — этому запросу их больше.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(5 * time.Minute))
	_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Minute))

	// сверх архива — запас на заголовки частей и поле name
	r.Body = http.MaxBytesReader(w, r.Body, service.MaxImportArchiveBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httputil.WriteError(w, http.StatusRequestEntityTooLarge, httputil.CodePayloadTooLarge,
				"Архив больше 64 МБ")
			return
		}
		wikiError(w, validation.New("file", "Ожидается архив в поле file (multipart/form-data)"))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		wikiError(w, validation.New("file", "Выберите ZIP-архив"))
		return
	}
	defer file.Close()

	ownerID, _ := ownermw.OwnerID(r.Context())
	result, err := h.svc.Import(r.Context(), ownerID, file, header.Size, header.Filename, r.FormValue("name"))
	if err != nil {
		wikiError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, result)
}

func writeZip(w http.ResponseWriter, name string, write func(*trackingWriter) error) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; "+encodeFilename(name))

	tw := &trackingWriter{w: w}
	// после первого байта архива JSON с ошибкой уже не отдать
	if err := write(tw); err != nil && !tw.written {
		wikiError(w, err)
	}
}

func wikiIDParam(w http.ResponseWriter, r *http.Request) (wiki.WikiID, bool) {
	id := chi.URLParam(r, "wikiId")
	if err := validation.Var(id, "wiki_id", "uuid"); err != nil {
		wikiError(w, err)
		return "", false
	}
	return wiki.WikiID(id), true
}

func wikiPageID(w http.ResponseWriter, r *http.Request) (wiki.WikiID, wiki.PageID, bool) {
	wikiID, ok := wikiIDParam(w, r)
	if !ok {
		return "", "", false
	}
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		wikiError(w, err)
		return "", "", false
	}
	return wikiID, wiki.PageID(id), true
}

// wikiParentParam: пустая строка и nil — корень.
func wikiParentParam(v *string) (*wiki.PageID, error) {
	if v == nil || *v == "" {
		return nil, nil
	}
	if err := validation.Var(*v, "parent_id", "uuid"); err != nil {
		return nil, err
	}
	id := wiki.PageID(*v)
	return &id, nil
}

func wikiError(w http.ResponseWriter, err error) {
	if attachmentError(w, err) {
		return
	}
	switch {
	case errors.Is(err, wiki.ErrWikiNotFound):
		writeNotFound(w, "Вики не найдена")
	case errors.Is(err, wiki.ErrWikiNameTaken):
		httputil.WriteValidationError(w, http.StatusConflict, httputil.CodeConflict,
			"Вики с таким названием уже есть",
			[]httputil.Violation{{Field: "name", Message: "Вики с таким названием уже есть"}})
	case errors.Is(err, wiki.ErrNotFound):
		writeNotFound(w, "Страница не найдена")
	case errors.Is(err, wiki.ErrTitleTaken):
		httputil.WriteValidationError(w, http.StatusConflict, httputil.CodeConflict,
			"Страница с таким названием здесь уже есть",
			[]httputil.Violation{{Field: "title", Message: "Страница с таким названием здесь уже есть"}})
	case errors.Is(err, wiki.ErrVersionConflict):
		httputil.WriteError(w, http.StatusConflict, httputil.CodeVersionConflict,
			"Страницу изменили, пока вы ее правили. Обновите ее и повторите правку")
	case errors.Is(err, wiki.ErrHasChildren):
		httputil.WriteError(w, http.StatusConflict, httputil.CodeHasChildren,
			"У страницы есть вложенные: удалите их вместе с ней")
	case errors.Is(err, wiki.ErrCyclicParent):
		writeCommonError(w, validation.New("parent_id", "Нельзя перенести страницу внутрь нее самой"))
	default:
		writeCommonError(w, err)
	}
}
