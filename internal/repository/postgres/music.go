package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/music"
)

// trackSummarySelect карточка трека: плейлисты — подзапросом, аудио и
// обложка — двумя LEFT JOIN по уникальному (track_id, kind).
const trackSummarySelect = `
	SELECT t.id, t.owner_id, t.title, t.artist, t.album, t.year, t.track_no, t.duration_ms,
		t.links, t.favorite, t.lyrics <> '', t.play_count, t.last_played_at, t.created_at, t.updated_at,
		ARRAY(SELECT pt.playlist_id FROM music_playlist_tracks pt WHERE pt.track_id = t.id ORDER BY pt.playlist_id),
		a.id, a.size, a.content_type, a.created_at, c.id, c.size, c.content_type, c.created_at`

const trackFrom = `
	FROM music_tracks t
	LEFT JOIN music_files a ON a.track_id = t.id AND a.kind = 'audio'
	LEFT JOIN music_files c ON c.track_id = t.id AND c.kind = 'cover'`

const musicFileColumns = `id, track_id, owner_id, kind, content_type, size, storage_key, created_at`

var trackOrder = map[music.Sort]string{
	music.SortAdded: `ORDER BY t.created_at DESC, t.id`,
	music.SortTitle: `ORDER BY lower(t.title), t.id`,
	// внутри альбома — по номеру трека, как на диске
	music.SortArtist: `ORDER BY lower(t.artist), lower(t.album), t.track_no NULLS LAST, lower(t.title), t.id`,
	music.SortPlayed: `ORDER BY t.last_played_at DESC NULLS LAST, t.created_at DESC, t.id`,
}

type MusicRepo struct {
	pool *pgxpool.Pool
}

func NewMusicRepo(pool *pgxpool.Pool) *MusicRepo {
	return &MusicRepo{pool: pool}
}

func (r *MusicRepo) List(ctx context.Context, ownerID string, filter music.ListFilter) ([]*music.Summary, error) {
	where := ` WHERE t.owner_id = ?`
	args := []any{ownerID}
	if filter.Query != "" {
		where += ` AND (t.title ILIKE ? ESCAPE '\' OR t.artist ILIKE ? ESCAPE '\' OR t.album ILIKE ? ESCAPE '\')`
		pattern := likePattern(filter.Query)
		args = append(args, pattern, pattern, pattern)
	}
	if filter.Artist != nil {
		where += ` AND lower(t.artist) = lower(?)`
		args = append(args, *filter.Artist)
	}
	if filter.Album != nil {
		where += ` AND lower(t.album) = lower(?)`
		args = append(args, *filter.Album)
	}
	if filter.Favorite {
		where += ` AND t.favorite`
	}
	if filter.Has != nil {
		switch *filter.Has {
		case music.HasFile:
			where += ` AND a.id IS NOT NULL`
		case music.HasLink:
			where += ` AND jsonb_array_length(t.links) > 0`
		case music.HasLyrics:
			where += ` AND t.lyrics <> ''`
		}
	}
	order, ok := trackOrder[filter.Sort]
	if !ok {
		order = trackOrder[music.SortAdded]
	}

	rows, err := r.pool.Query(ctx, rebind(trackSummarySelect+trackFrom+where+` `+order), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectTracks(rows)
}

func (r *MusicRepo) Get(ctx context.Context, ownerID string, id music.TrackID) (*music.Track, error) {
	t := &music.Track{}
	st := &trackScan{s: &t.Summary}
	dest := append(st.dest(), &t.Lyrics, &t.Note)
	err := r.pool.QueryRow(ctx,
		trackSummarySelect+`, t.lyrics, t.note`+trackFrom+` WHERE t.id = $1 AND t.owner_id = $2`,
		id, ownerID).Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, music.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	st.finish()
	return t, nil
}

func (r *MusicRepo) CountTracks(ctx context.Context, ownerID string, ids []music.TrackID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM music_tracks WHERE owner_id = $1 AND id = ANY($2)`,
		ownerID, idStrings(ids)).Scan(&n)
	return n, err
}

func (r *MusicRepo) Create(ctx context.Context, t *music.Track) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO music_tracks (id, owner_id, title, artist, album, year, track_no, duration_ms,
				links, lyrics, note, favorite, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			t.ID, t.OwnerID, t.Title, t.Artist, t.Album, t.Year, t.TrackNo, t.DurationMs,
			t.Links, t.Lyrics, t.Note, t.Favorite, t.CreatedAt, t.UpdatedAt)
		if err != nil {
			return err
		}
		return appendToPlaylists(ctx, tx, t.OwnerID, t.ID, t.PlaylistIDs)
	})
}

func (r *MusicRepo) Update(ctx context.Context, t *music.Track, playlists bool) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE music_tracks SET title = $1, artist = $2, album = $3, year = $4, track_no = $5,
				duration_ms = $6, links = $7, lyrics = $8, note = $9, favorite = $10, updated_at = $11
			 WHERE id = $12 AND owner_id = $13`,
			t.Title, t.Artist, t.Album, t.Year, t.TrackNo, t.DurationMs, t.Links, t.Lyrics, t.Note,
			t.Favorite, t.UpdatedAt, t.ID, t.OwnerID)
		if err != nil {
			return err
		}
		if !affectedOne(tag) {
			return music.ErrNotFound
		}
		if !playlists {
			return nil
		}
		// из снятых плейлистов — убрать; в оставленных место не меняется,
		// в новые — в конец
		ids := idStrings(t.PlaylistIDs)
		if _, err := tx.Exec(ctx,
			`DELETE FROM music_playlist_tracks WHERE track_id = $1 AND NOT (playlist_id = ANY($2))`,
			t.ID, ids); err != nil {
			return err
		}
		return appendToPlaylists(ctx, tx, t.OwnerID, t.ID, t.PlaylistIDs)
	})
}

// MarkPlayed не трогает updated_at: прослушивание — не правка трека.
func (r *MusicRepo) MarkPlayed(ctx context.Context, ownerID string, id music.TrackID) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE music_tracks SET play_count = play_count + 1, last_played_at = $1 WHERE id = $2 AND owner_id = $3`,
		time.Now().UTC(), id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return music.ErrNotFound
	}
	return nil
}

func (r *MusicRepo) Delete(ctx context.Context, ownerID string, id music.TrackID) ([]string, error) {
	var keys []string
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT storage_key FROM music_files WHERE track_id = $1 AND owner_id = $2`, id, ownerID)
		if err != nil {
			return err
		}
		keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM music_tracks WHERE id = $1 AND owner_id = $2`, id, ownerID)
		if err != nil {
			return err
		}
		if !affectedOne(tag) {
			return music.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *MusicRepo) GetFile(ctx context.Context, ownerID string, trackID music.TrackID, kind music.FileKind) (*music.File, error) {
	return scanMusicFile(r.pool.QueryRow(ctx,
		`SELECT `+musicFileColumns+` FROM music_files WHERE track_id = $1 AND owner_id = $2 AND kind = $3`,
		trackID, ownerID, kind))
}

func (r *MusicRepo) ReplaceFile(ctx context.Context, f *music.File, durationMs *int) (*music.File, error) {
	var old *music.File
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// строка трека блокируется: две замены одного файла разом иначе
		// обе прочитали бы «прежнего нет» и вторая упала бы на уникальном
		// индексе
		var exists bool
		err := tx.QueryRow(ctx,
			`SELECT true FROM music_tracks WHERE id = $1 AND owner_id = $2 FOR UPDATE`, f.TrackID, f.OwnerID,
		).Scan(&exists)
		if errors.Is(err, pgx.ErrNoRows) {
			return music.ErrNotFound
		}
		if err != nil {
			return err
		}

		old, err = scanMusicFile(tx.QueryRow(ctx,
			`DELETE FROM music_files WHERE track_id = $1 AND kind = $2 RETURNING `+musicFileColumns,
			f.TrackID, f.Kind))
		if errors.Is(err, music.ErrFileNotFound) {
			old, err = nil, nil
		}
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx,
			`INSERT INTO music_files (`+musicFileColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			f.ID, f.TrackID, f.OwnerID, f.Kind, f.ContentType, f.Size, f.StorageKey, f.CreatedAt); err != nil {
			return err
		}

		if f.Kind != music.KindAudio || durationMs == nil {
			return nil
		}
		_, err = tx.Exec(ctx,
			`UPDATE music_tracks SET duration_ms = $1, updated_at = $2 WHERE id = $3`,
			durationMs, f.CreatedAt, f.TrackID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return old, nil
}

func (r *MusicRepo) DeleteFile(ctx context.Context, ownerID string, trackID music.TrackID, kind music.FileKind) (*music.File, error) {
	return scanMusicFile(r.pool.QueryRow(ctx,
		`DELETE FROM music_files WHERE track_id = $1 AND owner_id = $2 AND kind = $3 RETURNING `+musicFileColumns,
		trackID, ownerID, kind))
}

func (r *MusicRepo) UsedBytes(ctx context.Context, ownerID string) (int64, error) {
	var used int64
	err := r.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(size), 0) FROM music_files WHERE owner_id = $1`, ownerID).Scan(&used)
	return used, err
}

// ── Плейлисты ───────────────────────────────────────────────────────────────

// playlistSelect плейлист со счетчиком, общей длительностью и обложками
// первых четырех треков с обложкой — для коллажа.
const playlistSelect = `
	SELECT p.id, p.owner_id, p.name, p.description, p.color, p.created_at, p.updated_at,
		(SELECT COUNT(*) FROM music_playlist_tracks pt WHERE pt.playlist_id = p.id),
		(SELECT COALESCE(SUM(t.duration_ms), 0) FROM music_playlist_tracks pt
			JOIN music_tracks t ON t.id = pt.track_id WHERE pt.playlist_id = p.id),
		ARRAY(SELECT pt.track_id || ':' || f.id FROM music_playlist_tracks pt
			JOIN music_files f ON f.track_id = pt.track_id AND f.kind = 'cover'
			WHERE pt.playlist_id = p.id ORDER BY pt.position, pt.track_id LIMIT 4)
	FROM music_playlists p`

func (r *MusicRepo) ListPlaylists(ctx context.Context, ownerID string) ([]*music.Playlist, error) {
	rows, err := r.pool.Query(ctx, playlistSelect+` WHERE p.owner_id = $1 ORDER BY lower(p.name), p.id`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*music.Playlist{}
	for rows.Next() {
		p, err := scanPlaylist(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *MusicRepo) GetPlaylist(ctx context.Context, ownerID string, id music.PlaylistID) (*music.PlaylistDetail, error) {
	p, err := scanPlaylist(r.pool.QueryRow(ctx, playlistSelect+` WHERE p.id = $1 AND p.owner_id = $2`, id, ownerID))
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx,
		trackSummarySelect+trackFrom+`
		JOIN music_playlist_tracks pl ON pl.track_id = t.id AND pl.playlist_id = $1
		WHERE t.owner_id = $2 ORDER BY pl.position, pl.added_at, t.id`, id, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, err := collectTracks(rows)
	if err != nil {
		return nil, err
	}
	return &music.PlaylistDetail{Playlist: *p, Items: items}, nil
}

func (r *MusicRepo) CountPlaylists(ctx context.Context, ownerID string, ids []music.PlaylistID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM music_playlists WHERE owner_id = $1 AND id = ANY($2)`,
		ownerID, idStrings(ids)).Scan(&n)
	return n, err
}

func (r *MusicRepo) CreatePlaylist(ctx context.Context, p *music.Playlist) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO music_playlists (id, owner_id, name, description, color, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		p.ID, p.OwnerID, p.Name, p.Description, p.Color, p.CreatedAt, p.UpdatedAt)
	return uniqueAs(err, music.ErrPlaylistNameTaken)
}

func (r *MusicRepo) UpdatePlaylist(ctx context.Context, p *music.Playlist) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE music_playlists SET name = $1, description = $2, color = $3, updated_at = $4
		 WHERE id = $5 AND owner_id = $6`,
		p.Name, p.Description, p.Color, p.UpdatedAt, p.ID, p.OwnerID)
	if err != nil {
		return uniqueAs(err, music.ErrPlaylistNameTaken)
	}
	if !affectedOne(tag) {
		return music.ErrPlaylistNotFound
	}
	return nil
}

func (r *MusicRepo) DeletePlaylist(ctx context.Context, ownerID string, id music.PlaylistID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM music_playlists WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return music.ErrPlaylistNotFound
	}
	return nil
}

// AddToPlaylist перенумеровывает весь плейлист: вставка в середину иначе
// требует сдвига хвоста, а плейлисты — сотни треков, не миллионы.
func (r *MusicRepo) AddToPlaylist(ctx context.Context, ownerID string, id music.PlaylistID, trackIDs []music.TrackID, position *int) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		order, err := lockPlaylistOrder(ctx, tx, ownerID, id)
		if err != nil {
			return err
		}
		fresh := make([]music.TrackID, 0, len(trackIDs))
		for _, t := range trackIDs {
			if !slices.Contains(order, t) {
				fresh = append(fresh, t)
			}
		}
		if len(fresh) == 0 {
			return nil
		}
		at := len(order)
		if position != nil && *position < at {
			at = *position
		}
		order = slices.Insert(order, at, fresh...)
		// новые строки вставляются с позицией -1, потом все получают
		// свои места одним UPDATE
		if _, err := tx.Exec(ctx,
			`INSERT INTO music_playlist_tracks (playlist_id, track_id, position, added_at)
			 SELECT $1, t.id, -1, $3 FROM music_tracks t WHERE t.owner_id = $4 AND t.id = ANY($2)`,
			id, idStrings(fresh), time.Now().UTC(), ownerID); err != nil {
			return err
		}
		return writePlaylistOrder(ctx, tx, id, order)
	})
}

func (r *MusicRepo) ReorderPlaylist(ctx context.Context, ownerID string, id music.PlaylistID, ids []music.TrackID) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		order, err := lockPlaylistOrder(ctx, tx, ownerID, id)
		if err != nil {
			return err
		}
		if len(order) != len(ids) {
			return music.ErrOrderMismatch
		}
		for _, t := range ids {
			if !slices.Contains(order, t) {
				return music.ErrOrderMismatch
			}
		}
		return writePlaylistOrder(ctx, tx, id, ids)
	})
}

// RemoveFromPlaylist оставляет дырку в позициях — порядку она не мешает.
func (r *MusicRepo) RemoveFromPlaylist(ctx context.Context, ownerID string, id music.PlaylistID, trackID music.TrackID) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM music_playlist_tracks pt USING music_playlists p
		 WHERE pt.playlist_id = p.id AND p.id = $1 AND p.owner_id = $2 AND pt.track_id = $3`,
		id, ownerID, trackID)
	if err != nil {
		return err
	}
	if affectedOne(tag) {
		return nil
	}
	// ничего не удалено: либо трека в плейлисте нет (не ошибка), либо
	// плейлиста нет вовсе
	var exists bool
	err = r.pool.QueryRow(ctx,
		`SELECT true FROM music_playlists WHERE id = $1 AND owner_id = $2`, id, ownerID).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		return music.ErrPlaylistNotFound
	}
	return err
}

// lockPlaylistOrder блокирует плейлист и возвращает его треки по порядку.
func lockPlaylistOrder(ctx context.Context, tx pgx.Tx, ownerID string, id music.PlaylistID) ([]music.TrackID, error) {
	var exists bool
	err := tx.QueryRow(ctx,
		`SELECT true FROM music_playlists WHERE id = $1 AND owner_id = $2 FOR UPDATE`, id, ownerID).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, music.ErrPlaylistNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx,
		`SELECT track_id FROM music_playlist_tracks WHERE playlist_id = $1 ORDER BY position, added_at, track_id`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[music.TrackID])
}

func writePlaylistOrder(ctx context.Context, tx pgx.Tx, id music.PlaylistID, order []music.TrackID) error {
	_, err := tx.Exec(ctx,
		`UPDATE music_playlist_tracks pt SET position = o.n - 1
		 FROM unnest($2::text[]) WITH ORDINALITY AS o(track_id, n)
		 WHERE pt.playlist_id = $1 AND pt.track_id = o.track_id`,
		id, idStrings(order))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE music_playlists SET updated_at = $1 WHERE id = $2`, time.Now().UTC(), id)
	return err
}

// appendToPlaylists ставит трек в конец плейлистов, где его еще нет. Только
// плейлисты владельца: чужой id молча не сработает, а сервис заранее
// проверил, что все ids — его.
func appendToPlaylists(ctx context.Context, tx pgx.Tx, ownerID string, trackID music.TrackID, ids []music.PlaylistID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO music_playlist_tracks (playlist_id, track_id, position, added_at)
		 SELECT p.id, $1,
			(SELECT COALESCE(MAX(pt.position), -1) + 1 FROM music_playlist_tracks pt WHERE pt.playlist_id = p.id),
			$4
		 FROM music_playlists p WHERE p.owner_id = $2 AND p.id = ANY($3)
		 ON CONFLICT (playlist_id, track_id) DO NOTHING`,
		trackID, ownerID, idStrings(ids), time.Now().UTC())
	return err
}

// ── Сканирование ────────────────────────────────────────────────────────────

func collectTracks(rows pgx.Rows) ([]*music.Summary, error) {
	out := []*music.Summary{}
	for rows.Next() {
		st := &trackScan{s: &music.Summary{}}
		if err := rows.Scan(st.dest()...); err != nil {
			return nil, err
		}
		st.finish()
		out = append(out, st.s)
	}
	return out, rows.Err()
}

// musicFileCols — колонки LEFT JOIN-а файла: у трека без файла они NULL.
type musicFileCols struct {
	id          *string
	size        *int64
	contentType *string
	createdAt   *time.Time
}

func (c *musicFileCols) info() *music.FileInfo {
	if c.id == nil {
		return nil
	}
	return &music.FileInfo{ID: music.FileID(*c.id), Size: *c.size, ContentType: *c.contentType, CreatedAt: c.createdAt.UTC()}
}

// trackScan промежуточные значения, которые не ложатся в Summary
// напрямую: плейлисты строками и колонки двух LEFT JOIN-ов файлов.
type trackScan struct {
	s            *music.Summary
	playlists    []string
	audio, cover musicFileCols
}

func (st *trackScan) dest() []any {
	s := st.s
	return []any{&s.ID, &s.OwnerID, &s.Title, &s.Artist, &s.Album, &s.Year, &s.TrackNo, &s.DurationMs,
		&s.Links, &s.Favorite, &s.HasLyrics, &s.PlayCount, &s.LastPlayedAt, &s.CreatedAt, &s.UpdatedAt,
		&st.playlists,
		&st.audio.id, &st.audio.size, &st.audio.contentType, &st.audio.createdAt,
		&st.cover.id, &st.cover.size, &st.cover.contentType, &st.cover.createdAt}
}

func (st *trackScan) finish() {
	s := st.s
	s.PlaylistIDs = make([]music.PlaylistID, len(st.playlists))
	for i, id := range st.playlists {
		s.PlaylistIDs[i] = music.PlaylistID(id)
	}
	if s.Links == nil {
		s.Links = []music.Link{}
	}
	s.File, s.Cover = st.audio.info(), st.cover.info()
	s.CreatedAt, s.UpdatedAt = s.CreatedAt.UTC(), s.UpdatedAt.UTC()
	s.LastPlayedAt = utcPtr(s.LastPlayedAt)
}

func scanMusicFile(row pgx.Row) (*music.File, error) {
	f := &music.File{}
	err := row.Scan(&f.ID, &f.TrackID, &f.OwnerID, &f.Kind, &f.ContentType, &f.Size, &f.StorageKey, &f.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, music.ErrFileNotFound
	}
	if err != nil {
		return nil, err
	}
	f.CreatedAt = f.CreatedAt.UTC()
	return f, nil
}

func scanPlaylist(row pgx.Row) (*music.Playlist, error) {
	p := &music.Playlist{}
	var covers []string
	err := row.Scan(&p.ID, &p.OwnerID, &p.Name, &p.Description, &p.Color, &p.CreatedAt, &p.UpdatedAt,
		&p.Tracks, &p.DurationMs, &covers)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, music.ErrPlaylistNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Covers = make([]music.CoverRef, 0, len(covers))
	for _, c := range covers {
		// "track_id:cover_id" — оба UUID, двоеточия в них нет
		track, cover, _ := strings.Cut(c, ":")
		p.Covers = append(p.Covers, music.CoverRef{TrackID: music.TrackID(track), CoverID: music.FileID(cover)})
	}
	p.CreatedAt, p.UpdatedAt = p.CreatedAt.UTC(), p.UpdatedAt.UTC()
	return p, nil
}

func idStrings[T ~string](ids []T) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}
