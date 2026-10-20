package company

import (
	"context"
	"io"

	"nexus/pkg/pagination"
)

// Filter списка: Query — по названию, сфере, описанию, тегам, ИНН и цифрам
// телефона; Tag и Relation — фильтры.
type Filter struct {
	Query    string
	Tag      string
	Relation string
}

type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Repository interface {
	// Create — ErrNameTaken, если такое название у владельца уже есть.
	Create(ctx context.Context, c *Company) error
	GetByID(ctx context.Context, ownerID string, id CompanyID) (*Company, error)
	// FindByName — без учета регистра; ErrNotFound, если нет.
	FindByName(ctx context.Context, ownerID, name string) (*Company, error)
	List(ctx context.Context, ownerID string, f Filter, p pagination.Params) (*pagination.Result[*Company], error)
	ListTags(ctx context.Context, ownerID string) ([]TagCount, error)
	Employees(ctx context.Context, ownerID string, id CompanyID) ([]Employee, error)
	// Update — ErrNameTaken при переименовании в занятое название.
	Update(ctx context.Context, c *Company) error
	// Delete удаляет компанию; контакты остаются. Контакт, у которого
	// кроме компании не было имени, получает ее название именем — иначе
	// он остался бы безымянным.
	Delete(ctx context.Context, ownerID string, id CompanyID) error
	SetLogo(ctx context.Context, ownerID string, id CompanyID, key *string, version int64) error

	ListInteractions(ctx context.Context, ownerID string, id CompanyID, p pagination.Params) (*pagination.Result[*Interaction], error)
	GetInteraction(ctx context.Context, ownerID string, id InteractionID) (*Interaction, error)
	CreateInteraction(ctx context.Context, i *Interaction) error
	UpdateInteraction(ctx context.Context, i *Interaction) error
	DeleteInteraction(ctx context.Context, ownerID string, id InteractionID) error
}

// LogoStorage — то же S3, что у фото контактов; в «Диске» не видно.
type LogoStorage interface {
	Put(ctx context.Context, path string, r io.Reader) error
	Get(ctx context.Context, path string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, path string) error
}
