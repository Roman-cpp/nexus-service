// Package contact — книга контактов пользователя.
package contact

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"nexus/internal/domain/channel"
)

// ContactID идентификатор контакта
type ContactID string

// Каналы связи — общие с компаниями, см. пакет channel.
type (
	Channel       = channel.Channel
	Messenger     = channel.Messenger
	MessengerType = channel.MessengerType
)

const (
	MessengerTelegram = channel.MessengerTelegram
	MessengerOther    = channel.MessengerOther
)

// Contact — контакт (агрегат). OwnerID и служебные поля фото и напоминаний
// наружу не уходят: владелец берется из сессии, фото отдается отдельным
// запросом по PhotoVersion.
type Contact struct {
	ID        ContactID `json:"id"`
	OwnerID   string    `json:"-"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	// CompanyID — компания из справочника; nil — не указана.
	CompanyID *string `json:"company_id"`
	// Company — название компании: его подставляет хранилище из
	// справочника, сам контакт названия не хранит.
	Company    string      `json:"company"`
	Position   string      `json:"position"`
	Phones     []Channel   `json:"phones"`
	Emails     []Channel   `json:"emails"`
	Messengers []Messenger `json:"messengers"`
	Addresses  []Channel   `json:"addresses"`
	Tags       []string    `json:"tags"`
	Note       string      `json:"note"`
	Favorite   bool        `json:"favorite"`
	// Birthday — 'YYYY-MM-DD' или '--MM-DD' (год неизвестен), nil — не указан.
	Birthday *string `json:"birthday"`
	// BirthdayRemindDays — за сколько дней напомнить (0 — в сам день),
	// nil — не напоминать.
	BirthdayRemindDays *int `json:"birthday_remind_days"`
	// TimeZone — пояс, в котором считаются 09:00 напоминания.
	TimeZone           string     `json:"time_zone"`
	BirthdayNextFireAt *time.Time `json:"-"`
	PhotoKey           *string    `json:"-"`
	// PhotoVersion — 0, если фото нет; меняется с каждой загрузкой, и клиент
	// кладет его в адрес фото, чтобы браузер не показывал старое из кеша.
	PhotoVersion int64     `json:"photo_version"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// DisplayName — как контакт подписывается: имя и фамилия, иначе компания.
func (c *Contact) DisplayName() string {
	name := strings.TrimSpace(c.FirstName + " " + c.LastName)
	if name == "" {
		return c.Company
	}
	return name
}

// NewContact собирает контакт из нормализованного Fields.
func NewContact(ownerID string, f Fields) *Contact {
	now := time.Now().UTC()
	c := &Contact{ID: newID(), OwnerID: ownerID, CreatedAt: now, UpdatedAt: now}
	c.assign(f)
	return c
}

// Replace перезаписывает поля контакта формой целиком: контакт правится
// формой, а не по одному полю, и «чего нет в форме — того нет и в
// контакте» проще и честнее, чем PATCH с трехзначной логикой у массивов.
func (c *Contact) Replace(f Fields) {
	c.assign(f)
	c.UpdatedAt = time.Now().UTC()
}

func (c *Contact) assign(f Fields) {
	c.FirstName, c.LastName = f.FirstName, f.LastName
	c.CompanyID, c.Position = f.CompanyID, f.Position
	c.Phones, c.Emails = f.Phones, f.Emails
	c.Messengers, c.Addresses = f.Messengers, f.Addresses
	c.Tags, c.Note, c.Favorite = f.Tags, f.Note, f.Favorite
	c.Birthday, c.BirthdayRemindDays = f.Birthday, f.BirthdayRemindDays
	c.TimeZone = f.TimeZone
}

func newID() ContactID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return ContactID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}
