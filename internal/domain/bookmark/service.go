package bookmark

import (
	"context"

	"nexus/pkg/pagination"
)

// Service интерфейс бизнес-логики менеджера закладок
type Service interface {
	Create(ctx context.Context, ownerID string, dto CreateDTO) (*Bookmark, error)
	GetByID(ctx context.Context, ownerID string, id BookmarkID) (*Bookmark, error)
	List(ctx context.Context, ownerID string, filter Filter, params pagination.Params) (*pagination.Result[*Bookmark], error)
	Update(ctx context.Context, ownerID string, id BookmarkID, dto UpdateDTO) (*Bookmark, error)
	Delete(ctx context.Context, ownerID string, id BookmarkID) error

	CreateGroup(ctx context.Context, ownerID string, dto CreateGroupDTO) (*Group, error)
	GetGroupByID(ctx context.Context, ownerID string, id GroupID) (*Group, error)
	ListGroups(ctx context.Context, ownerID string) ([]*Group, error)
	UpdateGroup(ctx context.Context, ownerID string, id GroupID, dto UpdateGroupDTO) (*Group, error)
	DeleteGroup(ctx context.Context, ownerID string, id GroupID) error

	CreateTag(ctx context.Context, ownerID string, dto CreateTagDTO) (*Tag, error)
	ListTags(ctx context.Context, ownerID string) ([]*Tag, error)
	DeleteTag(ctx context.Context, ownerID string, id TagID) error
}
