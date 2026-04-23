package pagination

// Params параметры пагинации
type Params struct {
	Page  int
	Limit int
}

// Result результат запроса с пагинацией
type Result[T any] struct {
	Items      []T `json:"items"`
	Total      int `json:"total"`
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	TotalPages int `json:"total_pages"`
}
