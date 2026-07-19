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
	GetBookmarkByID(ctx context.Context, id BookmarkID) (*Bookmark, error)
	ListBookmarks(ctx context.Context, filter Filter, params pagination.Params) (*pagination.Result[*Bookmark], error)
	UpdateBookmark(ctx context.Context, b *Bookmark) error
	DeleteBookmark(ctx context.Context, id BookmarkID) error

	CreateGroup(ctx context.Context, g *Group) error
	GetGroupByID(ctx context.Context, id GroupID) (*Group, error)
	ListGroups(ctx context.Context) ([]*Group, error)
	UpdateGroup(ctx context.Context, g *Group) error
	DeleteGroup(ctx context.Context, id GroupID) error

	CreateTag(ctx context.Context, t *Tag) error
	GetTagByName(ctx context.Context, name string) (*Tag, error)
	ListTags(ctx context.Context) ([]*Tag, error)
	DeleteTag(ctx context.Context, id TagID) error
}
