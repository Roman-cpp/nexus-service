package catalog

// CreateDTO параметры создания каталога
type CreateDTO struct {
	Name     string
	ParentID *CatalogID
}

// UpdateDTO частичное изменение каталога: переименование и/или перенос
// к другому родителю. Вложенное содержимое не трогается — подкаталоги и
// файлы ссылаются на родителя по идентификатору, поэтому всё поддерево
// переезжает вместе с каталогом само собой.
type UpdateDTO struct {
	// Name nil — имя не меняется
	Name *string
	// Move true — каталог переезжает к ParentID; ParentID при этом nil
	// означает корень хранилища
	Move     bool
	ParentID *CatalogID
}
