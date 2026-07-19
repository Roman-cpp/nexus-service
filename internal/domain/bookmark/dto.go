package bookmark

import (
	"net/url"
	"strings"
)

type CreateDTO struct {
	URL         string
	Title       string
	Description string
	GroupID     *GroupID
	TagNames    []string
}

type UpdateDTO struct {
	URL         string
	Title       string
	Description string
	GroupID     *GroupID
	TagNames    []string
}

type CreateGroupDTO struct {
	Name string
}

type UpdateGroupDTO struct {
	Name string
}

type CreateTagDTO struct {
	Name string
}

func (dto CreateDTO) Validate() error {
	return validateBookmark(dto.URL, dto.Title)
}

func (dto UpdateDTO) Validate() error {
	return validateBookmark(dto.URL, dto.Title)
}

func (dto CreateGroupDTO) Validate() error {
	return validateName(dto.Name)
}

func (dto UpdateGroupDTO) Validate() error {
	return validateName(dto.Name)
}

func (dto CreateTagDTO) Validate() error {
	return validateName(NormalizeTagName(dto.Name))
}

// NormalizeTagName приводит имя тега к каноническому виду
func NormalizeTagName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func validateBookmark(rawURL, title string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ErrInvalidURL
	}
	if strings.TrimSpace(title) == "" {
		return ErrInvalidTitle
	}
	return nil
}

func validateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return ErrInvalidName
	}
	return nil
}
