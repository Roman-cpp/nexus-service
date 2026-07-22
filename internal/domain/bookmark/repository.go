package bookmark

import (
	"context"

	"nexus/pkg/pagination"
)

// Filter параметры фильтрации списка закладок
type Filter struct {
	GroupID GroupID
	Tag     string
}

// Repository интерфейс хранилища закладок
type Repository interface {
	CreateBookmark(ctx context.Context, b *Bookmark) error
	GetBookmarkByID(ctx context.Context, ownerID string, id BookmarkID) (*Bookmark, error)
	ListBookmarks(ctx context.Context, ownerID string, filter Filter, params pagination.Params) (*pagination.Result[*Bookmark], error)
	UpdateBookmark(ctx context.Context, b *Bookmark) error
	DeleteBookmark(ctx context.Context, ownerID string, id BookmarkID) error

	CreateGroup(ctx context.Context, g *Group) error
	GetGroupByID(ctx context.Context, ownerID string, id GroupID) (*Group, error)
	ListGroups(ctx context.Context, ownerID string) ([]*Group, error)
	UpdateGroup(ctx context.Context, g *Group) error
	DeleteGroup(ctx context.Context, ownerID string, id GroupID) error

	CreateTag(ctx context.Context, t *Tag) error
	GetTagByName(ctx context.Context, ownerID string, name string) (*Tag, error)
	ListTags(ctx context.Context, ownerID string) ([]*Tag, error)
	DeleteTag(ctx context.Context, ownerID string, id TagID) error
}
