package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/library"
)

// bookSummarySelect карточка книги: полки — подзапросом, PDF и обложка —
// двумя LEFT JOIN по уникальному (book_id, kind).
const bookSummarySelect = `
	SELECT b.id, b.owner_id, b.title, b.authors, b.year, b.url, b.status, b.rating,
		b.started_on, b.finished_on, b.current_page, b.page_count, b.last_read_at,
		b.created_at, b.updated_at,
		ARRAY(SELECT bs.shelf_id FROM library_book_shelves bs WHERE bs.book_id = b.id ORDER BY bs.shelf_id),
		p.id, p.size, p.created_at, c.id, c.size, c.created_at`

const bookFrom = `
	FROM library_books b
	LEFT JOIN library_files p ON p.book_id = b.id AND p.kind = 'pdf'
	LEFT JOIN library_files c ON c.book_id = b.id AND c.kind = 'cover'`

const libraryFileColumns = `id, book_id, owner_id, kind, content_type, size, storage_key, created_at`

var bookOrder = map[library.Sort]string{
	library.SortUpdated:  `ORDER BY b.updated_at DESC, b.id`,
	library.SortTitle:    `ORDER BY lower(b.title), b.id`,
	library.SortLastRead: `ORDER BY b.last_read_at DESC NULLS LAST, b.updated_at DESC, b.id`,
	library.SortAdded:    `ORDER BY b.created_at DESC, b.id`,
}

type LibraryRepo struct {
	pool *pgxpool.Pool
}

func NewLibraryRepo(pool *pgxpool.Pool) *LibraryRepo {
	return &LibraryRepo{pool: pool}
}

func (r *LibraryRepo) List(ctx context.Context, ownerID string, filter library.ListFilter) ([]*library.Summary, error) {
	where := ` WHERE b.owner_id = ?`
	args := []any{ownerID}
	if filter.Status != nil {
		where += ` AND b.status = ?`
		args = append(args, *filter.Status)
	}
	if filter.ShelfID != nil {
		where += ` AND EXISTS (SELECT 1 FROM library_book_shelves bs WHERE bs.book_id = b.id AND bs.shelf_id = ?)`
		args = append(args, *filter.ShelfID)
	}
	if filter.Query != "" {
		where += ` AND (b.title ILIKE ? ESCAPE '\' OR array_to_string(b.authors, ' ') ILIKE ? ESCAPE '\')`
		pattern := likePattern(filter.Query)
		args = append(args, pattern, pattern)
	}
	order, ok := bookOrder[filter.Sort]
	if !ok {
		order = bookOrder[library.SortUpdated]
	}

	rows, err := r.pool.Query(ctx, rebind(bookSummarySelect+bookFrom+where+` `+order), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*library.Summary{}
	for rows.Next() {
		st := newSummaryScan(&library.Summary{})
		if err := rows.Scan(st.dest()...); err != nil {
			return nil, err
		}
		st.finish()
		out = append(out, st.s)
	}
	return out, rows.Err()
}

func (r *LibraryRepo) Get(ctx context.Context, ownerID string, id library.BookID) (*library.Book, error) {
	return getBook(ctx, r.pool, ownerID, id)
}

func (r *LibraryRepo) Create(ctx context.Context, b *library.Book) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO library_books (id, owner_id, title, authors, year, description, url, status, rating,
				started_on, finished_on, note, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			b.ID, b.OwnerID, b.Title, b.Authors, b.Year, b.Description, b.URL, b.Status, b.Rating,
			b.StartedOn, b.FinishedOn, b.Note, b.CreatedAt, b.UpdatedAt)
		if err != nil {
			return err
		}
		return setBookShelves(ctx, tx, b)
	})
}

func (r *LibraryRepo) Update(ctx context.Context, b *library.Book, shelves bool) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE library_books SET title = $1, authors = $2, year = $3, description = $4, url = $5,
				status = $6, rating = $7, started_on = $8, finished_on = $9, note = $10, updated_at = $11
			 WHERE id = $12 AND owner_id = $13`,
			b.Title, b.Authors, b.Year, b.Description, b.URL, b.Status, b.Rating,
			b.StartedOn, b.FinishedOn, b.Note, b.UpdatedAt, b.ID, b.OwnerID)
		if err != nil {
			return err
		}
		if !affectedOne(tag) {
			return library.ErrNotFound
		}
		if !shelves {
			return nil
		}
		if _, err := tx.Exec(ctx, `DELETE FROM library_book_shelves WHERE book_id = $1`, b.ID); err != nil {
			return err
		}
		return setBookShelves(ctx, tx, b)
	})
}

// SaveProgress не трогает updated_at: чтение — не правка карточки, и книга
// не должна всплывать в «Недавно измененных» от каждой страницы.
func (r *LibraryRepo) SaveProgress(ctx context.Context, b *library.Book) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE library_books SET current_page = $1, last_read_at = $2, status = $3, started_on = $4
		 WHERE id = $5 AND owner_id = $6`,
		b.CurrentPage, b.LastReadAt, b.Status, b.StartedOn, b.ID, b.OwnerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return library.ErrNotFound
	}
	return nil
}

func (r *LibraryRepo) Delete(ctx context.Context, ownerID string, id library.BookID) ([]string, error) {
	var keys []string
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT storage_key FROM library_files WHERE book_id = $1 AND owner_id = $2`, id, ownerID)
		if err != nil {
			return err
		}
		keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM library_books WHERE id = $1 AND owner_id = $2`, id, ownerID)
		if err != nil {
			return err
		}
		if !affectedOne(tag) {
			return library.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *LibraryRepo) GetFile(ctx context.Context, ownerID string, bookID library.BookID, kind library.FileKind) (*library.File, error) {
	return scanLibraryFile(r.pool.QueryRow(ctx,
		`SELECT `+libraryFileColumns+` FROM library_files WHERE book_id = $1 AND owner_id = $2 AND kind = $3`,
		bookID, ownerID, kind))
}

func (r *LibraryRepo) ReplaceFile(ctx context.Context, f *library.File, pageCount *int) (*library.File, error) {
	var old *library.File
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// строка книги блокируется: две замены одного файла разом иначе
		// обе прочитали бы «прежнего нет» и вторая упала бы на уникальном
		// индексе
		var exists bool
		err := tx.QueryRow(ctx,
			`SELECT true FROM library_books WHERE id = $1 AND owner_id = $2 FOR UPDATE`, f.BookID, f.OwnerID,
		).Scan(&exists)
		if errors.Is(err, pgx.ErrNoRows) {
			return library.ErrNotFound
		}
		if err != nil {
			return err
		}

		old, err = scanLibraryFile(tx.QueryRow(ctx,
			`DELETE FROM library_files WHERE book_id = $1 AND kind = $2 RETURNING `+libraryFileColumns,
			f.BookID, f.Kind))
		if errors.Is(err, library.ErrFileNotFound) {
			old, err = nil, nil
		}
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx,
			`INSERT INTO library_files (`+libraryFileColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			f.ID, f.BookID, f.OwnerID, f.Kind, f.ContentType, f.Size, f.StorageKey, f.CreatedAt); err != nil {
			return err
		}

		if f.Kind != library.KindPDF {
			return nil
		}
		if _, err := tx.Exec(ctx,
			`UPDATE library_books SET current_page = NULL, page_count = $1, updated_at = $2 WHERE id = $3`,
			pageCount, f.CreatedAt, f.BookID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM library_page_marks WHERE book_id = $1`, f.BookID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return old, nil
}

func (r *LibraryRepo) DeleteFile(ctx context.Context, ownerID string, bookID library.BookID, kind library.FileKind) (*library.File, error) {
	var f *library.File
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var err error
		f, err = scanLibraryFile(tx.QueryRow(ctx,
			`DELETE FROM library_files WHERE book_id = $1 AND owner_id = $2 AND kind = $3 RETURNING `+libraryFileColumns,
			bookID, ownerID, kind))
		if err != nil {
			return err
		}
		if kind != library.KindPDF {
			return nil
		}
		// без файла читать нечего: прогресс и закладки относились к нему
		if _, err := tx.Exec(ctx,
			`UPDATE library_books SET current_page = NULL, page_count = NULL, updated_at = $1 WHERE id = $2`,
			time.Now().UTC(), bookID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM library_page_marks WHERE book_id = $1`, bookID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (r *LibraryRepo) UsedBytes(ctx context.Context, ownerID string) (int64, error) {
	var used int64
	err := r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(size), 0) FROM library_files WHERE owner_id = $1`, ownerID).Scan(&used)
	return used, err
}

// ── Полки ───────────────────────────────────────────────────────────────────

const shelfSelect = `
	SELECT s.id, s.owner_id, s.name, s.color, s.created_at, s.updated_at,
		(SELECT COUNT(*) FROM library_book_shelves bs WHERE bs.shelf_id = s.id)
	FROM library_shelves s`

func (r *LibraryRepo) ListShelves(ctx context.Context, ownerID string) ([]*library.Shelf, error) {
	rows, err := r.pool.Query(ctx, shelfSelect+` WHERE s.owner_id = $1 ORDER BY lower(s.name), s.id`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*library.Shelf{}
	for rows.Next() {
		s, err := scanShelf(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *LibraryRepo) GetShelf(ctx context.Context, ownerID string, id library.ShelfID) (*library.Shelf, error) {
	return scanShelf(r.pool.QueryRow(ctx, shelfSelect+` WHERE s.id = $1 AND s.owner_id = $2`, id, ownerID))
}

func (r *LibraryRepo) CountShelves(ctx context.Context, ownerID string, ids []library.ShelfID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM library_shelves WHERE owner_id = $1 AND id = ANY($2)`,
		ownerID, shelfStrings(ids)).Scan(&n)
	return n, err
}

func (r *LibraryRepo) CreateShelf(ctx context.Context, s *library.Shelf) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO library_shelves (id, owner_id, name, color, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		s.ID, s.OwnerID, s.Name, s.Color, s.CreatedAt, s.UpdatedAt)
	return uniqueAs(err, library.ErrShelfNameTaken)
}

func (r *LibraryRepo) UpdateShelf(ctx context.Context, s *library.Shelf) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE library_shelves SET name = $1, color = $2, updated_at = $3 WHERE id = $4 AND owner_id = $5`,
		s.Name, s.Color, s.UpdatedAt, s.ID, s.OwnerID)
	if err != nil {
		return uniqueAs(err, library.ErrShelfNameTaken)
	}
	if !affectedOne(tag) {
		return library.ErrShelfNotFound
	}
	return nil
}

func (r *LibraryRepo) DeleteShelf(ctx context.Context, ownerID string, id library.ShelfID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM library_shelves WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return library.ErrShelfNotFound
	}
	return nil
}

// ── Закладки страниц ────────────────────────────────────────────────────────

const pageMarkColumns = `id, book_id, owner_id, page, label, created_at`

func (r *LibraryRepo) ListMarks(ctx context.Context, ownerID string, bookID library.BookID) ([]*library.PageMark, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+pageMarkColumns+` FROM library_page_marks WHERE book_id = $1 AND owner_id = $2
		 ORDER BY page, created_at, id`, bookID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*library.PageMark{}
	for rows.Next() {
		m, err := scanPageMark(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *LibraryRepo) GetMark(ctx context.Context, ownerID string, bookID library.BookID, id library.MarkID) (*library.PageMark, error) {
	return scanPageMark(r.pool.QueryRow(ctx,
		`SELECT `+pageMarkColumns+` FROM library_page_marks WHERE id = $1 AND book_id = $2 AND owner_id = $3`,
		id, bookID, ownerID))
}

func (r *LibraryRepo) CreateMark(ctx context.Context, m *library.PageMark) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO library_page_marks (`+pageMarkColumns+`) VALUES ($1, $2, $3, $4, $5, $6)`,
		m.ID, m.BookID, m.OwnerID, m.Page, m.Label, m.CreatedAt)
	return err
}

func (r *LibraryRepo) UpdateMark(ctx context.Context, m *library.PageMark) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE library_page_marks SET label = $1 WHERE id = $2 AND book_id = $3 AND owner_id = $4`,
		m.Label, m.ID, m.BookID, m.OwnerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return library.ErrMarkNotFound
	}
	return nil
}

func (r *LibraryRepo) DeleteMark(ctx context.Context, ownerID string, bookID library.BookID, id library.MarkID) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM library_page_marks WHERE id = $1 AND book_id = $2 AND owner_id = $3`, id, bookID, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return library.ErrMarkNotFound
	}
	return nil
}

// ── Сканирование ────────────────────────────────────────────────────────────

// querier — и пул, и транзакция.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func getBook(ctx context.Context, q querier, ownerID string, id library.BookID) (*library.Book, error) {
	b := &library.Book{}
	st := newSummaryScan(&b.Summary)
	dest := append(st.dest(), &b.Description, &b.Note)
	err := q.QueryRow(ctx,
		bookSummarySelect+`, b.description, b.note`+bookFrom+` WHERE b.id = $1 AND b.owner_id = $2`,
		id, ownerID).Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, library.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	st.finish()
	return b, nil
}

// fileCols — колонки LEFT JOIN-а файла: у книги без файла они NULL.
type fileCols struct {
	id        *string
	size      *int64
	createdAt *time.Time
}

func (c *fileCols) info() *library.FileInfo {
	if c.id == nil {
		return nil
	}
	return &library.FileInfo{ID: library.FileID(*c.id), Size: *c.size, CreatedAt: c.createdAt.UTC()}
}

// summaryScan промежуточные значения, которые не ложатся в Summary
// напрямую: полки строками и колонки двух LEFT JOIN-ов файлов.
type summaryScan struct {
	s          *library.Summary
	shelves    []string
	pdf, cover fileCols
}

func newSummaryScan(s *library.Summary) *summaryScan {
	return &summaryScan{s: s}
}

func (st *summaryScan) dest() []any {
	s := st.s
	return []any{&s.ID, &s.OwnerID, &s.Title, &s.Authors, &s.Year, &s.URL, &s.Status, &s.Rating,
		&s.StartedOn, &s.FinishedOn, &s.CurrentPage, &s.PageCount, &s.LastReadAt,
		&s.CreatedAt, &s.UpdatedAt, &st.shelves,
		&st.pdf.id, &st.pdf.size, &st.pdf.createdAt, &st.cover.id, &st.cover.size, &st.cover.createdAt}
}

func (st *summaryScan) finish() {
	s := st.s
	s.ShelfIDs = make([]library.ShelfID, len(st.shelves))
	for i, id := range st.shelves {
		s.ShelfIDs[i] = library.ShelfID(id)
	}
	if s.Authors == nil {
		s.Authors = []string{}
	}
	s.File, s.Cover = st.pdf.info(), st.cover.info()
	s.CreatedAt, s.UpdatedAt = s.CreatedAt.UTC(), s.UpdatedAt.UTC()
	s.LastReadAt = utcPtr(s.LastReadAt)
}

func setBookShelves(ctx context.Context, tx pgx.Tx, b *library.Book) error {
	if len(b.ShelfIDs) == 0 {
		return nil
	}
	// только полки владельца: чужой id молча не встанет, а сервис заранее
	// проверил, что все ids — его
	_, err := tx.Exec(ctx,
		`INSERT INTO library_book_shelves (book_id, shelf_id)
		 SELECT $1, id FROM library_shelves WHERE owner_id = $2 AND id = ANY($3)`,
		b.ID, b.OwnerID, shelfStrings(b.ShelfIDs))
	return err
}

func shelfStrings(ids []library.ShelfID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

func scanLibraryFile(row pgx.Row) (*library.File, error) {
	f := &library.File{}
	err := row.Scan(&f.ID, &f.BookID, &f.OwnerID, &f.Kind, &f.ContentType, &f.Size, &f.StorageKey, &f.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, library.ErrFileNotFound
	}
	if err != nil {
		return nil, err
	}
	f.CreatedAt = f.CreatedAt.UTC()
	return f, nil
}

func scanShelf(row pgx.Row) (*library.Shelf, error) {
	s := &library.Shelf{}
	err := row.Scan(&s.ID, &s.OwnerID, &s.Name, &s.Color, &s.CreatedAt, &s.UpdatedAt, &s.Books)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, library.ErrShelfNotFound
	}
	if err != nil {
		return nil, err
	}
	s.CreatedAt, s.UpdatedAt = s.CreatedAt.UTC(), s.UpdatedAt.UTC()
	return s, nil
}

func scanPageMark(row pgx.Row) (*library.PageMark, error) {
	m := &library.PageMark{}
	err := row.Scan(&m.ID, &m.BookID, &m.OwnerID, &m.Page, &m.Label, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, library.ErrMarkNotFound
	}
	if err != nil {
		return nil, err
	}
	m.CreatedAt = m.CreatedAt.UTC()
	return m, nil
}
