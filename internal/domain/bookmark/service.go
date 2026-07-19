package bookmark

import (
	"context"

	"nexus/pkg/pagination"
)

// Service интерфейс бизнес-логики менеджера закладок
type Service interface {
	Create(ctx context.Context, dto CreateDTO) (*Bookmark, error)
	GetByID(ctx context.Context, id BookmarkID) (*Bookmark, error)
	List(ctx context.Context, filter Filter, params pagination.Params) (*pagination.Result[*Bookmark], error)
	Update(ctx context.Context, id BookmarkID, dto UpdateDTO) (*Bookmark, error)
	Delete(ctx context.Context, id BookmarkID) error

	CreateGroup(ctx context.Context, dto CreateGroupDTO) (*Group, error)
	GetGroupByID(ctx context.Context, id GroupID) (*Group, error)
	ListGroups(ctx context.Context) ([]*Group, error)
	UpdateGroup(ctx context.Context, id GroupID, dto UpdateGroupDTO) (*Group, error)
	DeleteGroup(ctx context.Context, id GroupID) error

	CreateTag(ctx context.Context, dto CreateTagDTO) (*Tag, error)
	ListTags(ctx context.Context) ([]*Tag, error)
	DeleteTag(ctx context.Context, id TagID) error
}
