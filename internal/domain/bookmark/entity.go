package bookmark

import (
	"crypto/rand"
	"fmt"
	"time"
)

// BookmarkID идентификатор закладки
type BookmarkID string

// GroupID идентификатор группы закладок
type GroupID string

// TagID идентификатор тега
type TagID string

// Bookmark представляет закладку (агрегат)
type Bookmark struct {
	ID          BookmarkID `json:"id"`
	OwnerID     string     `json:"owner_id"`
	URL         string     `json:"url"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	GroupID     *GroupID   `json:"group_id,omitempty"`
	Tags        []*Tag     `json:"tags"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Group представляет группу закладок
type Group struct {
	ID        GroupID   `json:"id"`
	OwnerID   string    `json:"owner_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Tag представляет тег закладки
type Tag struct {
	ID        TagID     `json:"id"`
	OwnerID   string    `json:"owner_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// NewBookmark создает новую закладку
func NewBookmark(ownerID, url, title, description string, groupID *GroupID, tags []*Tag) *Bookmark {
	if tags == nil {
		tags = []*Tag{}
	}
	return &Bookmark{
		ID:          BookmarkID(newID()),
		OwnerID:     ownerID,
		URL:         url,
		Title:       title,
		Description: description,
		GroupID:     groupID,
		Tags:        tags,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
}

// NewGroup создает новую группу закладок
func NewGroup(ownerID, name string) *Group {
	return &Group{
		ID:        GroupID(newID()),
		OwnerID:   ownerID,
		Name:      name,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// NewTag создает новый тег
func NewTag(ownerID, name string) *Tag {
	return &Tag{
		ID:        TagID(newID()),
		OwnerID:   ownerID,
		Name:      name,
		CreatedAt: time.Now(),
	}
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
