package catalog

// CreateDTO параметры создания каталога
type CreateDTO struct {
	Name     string
	ParentID *CatalogID
}

// UpdateDTO параметры переименования каталога
type UpdateDTO struct {
	Name string
}
