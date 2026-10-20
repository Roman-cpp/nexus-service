package contact

import (
	"context"
	"errors"
	"io"
	"time"

	"nexus/pkg/pagination"
)

var (
	// ErrNotFound контакта нет либо он чужой — снаружи неразличимо.
	ErrNotFound = errors.New("contact not found")
	// ErrNoPhoto у контакта нет фото.
	ErrNoPhoto = errors.New("contact: no photo")
	// ErrBadPhoto загружено не изображение JPEG/PNG или оно слишком большое.
	ErrBadPhoto = errors.New("contact: bad photo")
)

// Filter списка. Query ищет по имени, компании, должности, тегам, почтам и
// телефонам (по цифрам: «9991234» найдет «+7 999 123-45-67»).
type Filter struct {
	Query    string
	Tag      string
	Favorite bool
}

// TagCount — тег и сколько у него контактов, для чипов фильтра.
type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ReplaceStats — что сделала замена книги целиком.
type ReplaceStats struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
	Deleted int `json:"deleted"`
}

type Repository interface {
	Create(ctx context.Context, c *Contact) error
	GetByID(ctx context.Context, ownerID string, id ContactID) (*Contact, error)
	// List — по алфавиту отображаемого имени.
	List(ctx context.Context, ownerID string, f Filter, p pagination.Params) (*pagination.Result[*Contact], error)
	// Update пишет поля формы и момент напоминания; фото не трогает.
	Update(ctx context.Context, c *Contact) error
	Delete(ctx context.Context, ownerID string, id ContactID) error
	// SetPhoto ставит ключ и версию фото (nil — фото убрано).
	SetPhoto(ctx context.Context, ownerID string, id ContactID, key *string, version int64) error
	ListTags(ctx context.Context, ownerID string) ([]TagCount, error)
	// ListWithBirthdays — все контакты владельца с днем рождения: для
	// календаря. Книга личная, сотни записей, а не миллионы.
	ListWithBirthdays(ctx context.Context, ownerID string) ([]*Contact, error)
	// ListAll — вся книга по алфавиту: для выгрузки файлом.
	ListAll(ctx context.Context, ownerID string) ([]*Contact, error)
	// ForeignIDs — какие из ids заняты контактами других владельцев: файл
	// мог прийти из чужой книги, и таким контактам нужны новые id.
	ForeignIDs(ctx context.Context, ownerID string, ids []ContactID) ([]ContactID, error)
	// ReplaceAll заменяет книгу владельца целиком, в одной транзакции:
	// контакты, которых нет в contacts, удаляются, остальные пишутся —
	// прежние заменой (created_at остается), новые вставкой. staleKeys —
	// ключи фото, на которые после замены никто не ссылается.
	ReplaceAll(ctx context.Context, ownerID string, contacts []*Contact) (stats ReplaceStats, staleKeys []string, err error)
	// ClaimDueBirthdays забирает напоминания, чей момент наступил, и сразу
	// переносит их на следующий год функцией advance — в одной транзакции,
	// поэтому два экземпляра сервиса не пришлют одно напоминание дважды.
	ClaimDueBirthdays(ctx context.Context, now time.Time, limit int, advance func(*Contact) *time.Time) ([]DueBirthday, error)
}

// PhotoStorage — хранилище фото; то же S3, что у «Диска», но фото в
// «Диске» не видны.
type PhotoStorage interface {
	Put(ctx context.Context, path string, r io.Reader) error
	Get(ctx context.Context, path string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, path string) error
}
