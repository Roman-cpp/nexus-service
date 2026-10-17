package contact

import (
	"strings"
	"time"

	"nexus/internal/domain/channel"
	"nexus/pkg/validation"
)

const (
	maxTags      = 20
	maxTagLength = 50
)

// Fields — все редактируемые поля контакта: и для создания, и для замены.
//
// Компания задается одним из двух способов: CompanyID — выбрана из
// справочника; Company — вписана названием, и сервис найдет ее в
// справочнике или заведет новую.
type Fields struct {
	FirstName          string
	LastName           string
	CompanyID          *string
	Company            string
	Position           string
	Phones             []Channel
	Emails             []Channel
	Messengers         []Messenger
	Addresses          []Channel
	Tags               []string
	Note               string
	Favorite           bool
	Birthday           *string
	BirthdayRemindDays *int
	TimeZone           string
}

// Normalize чистит ввод: пробелы по краям, пустые строки каналов, повторы
// тегов без учета регистра.
func (f *Fields) Normalize() {
	f.FirstName, f.LastName = channel.Line(f.FirstName), channel.Line(f.LastName)
	f.Company, f.Position = channel.Line(f.Company), channel.Line(f.Position)
	f.Note = validation.StripControl(f.Note)
	f.TimeZone = strings.TrimSpace(f.TimeZone)

	f.Phones, f.Emails, f.Addresses = channel.Normalize(f.Phones), channel.Normalize(f.Emails), channel.Normalize(f.Addresses)
	f.Messengers = channel.NormalizeMessengers(f.Messengers)
	f.Tags = channel.NormalizeTags(f.Tags)

	if f.CompanyID != nil && strings.TrimSpace(*f.CompanyID) == "" {
		f.CompanyID = nil
	}
	if f.Birthday != nil {
		b := strings.TrimSpace(*f.Birthday)
		if b == "" {
			f.Birthday = nil
		} else {
			f.Birthday = &b
		}
	}
	// без дня рождения напоминать не о чем
	if f.Birthday == nil {
		f.BirthdayRemindDays = nil
	}
	if f.TimeZone == "" {
		f.TimeZone = "UTC"
	}
}

type tagged struct {
	FirstName string `field:"first_name" validate:"max=100"`
	LastName  string `field:"last_name" validate:"max=100"`
	Company   string `field:"company" validate:"max=200"`
	Position  string `field:"position" validate:"max=200"`
	Note      string `field:"note" validate:"max=10000"`
}

// Validate проверяет нормализованные поля.
func (f Fields) Validate() error {
	errs := &channel.Errors{}
	if err := validation.Struct(tagged{f.FirstName, f.LastName, f.Company, f.Position, f.Note}); err != nil {
		tv, ok := err.(validation.Errors)
		if !ok {
			return err
		}
		errs.Errors = append(errs.Errors, tv...)
	}

	if f.FirstName == "" && f.LastName == "" && f.CompanyID == nil && f.Company == "" {
		errs.Add("first_name", "Укажите имя, фамилию или компанию")
	}
	if f.CompanyID != nil {
		if err := validation.Var(*f.CompanyID, "company_id", "uuid"); err != nil {
			errs.Add("company_id", "Некорректная компания")
		}
	}

	errs.Phones(f.Phones)
	errs.Emails(f.Emails)
	errs.Messengers(f.Messengers)
	errs.Addresses(f.Addresses)
	errs.Tags(f.Tags, maxTags, maxTagLength)

	if f.Birthday != nil {
		if _, _, _, err := ParseBirthday(*f.Birthday); err != nil {
			errs.Add("birthday", "Дата — ГГГГ-ММ-ДД или --ММ-ДД без года")
		}
	}
	if d := f.BirthdayRemindDays; d != nil && (*d < 0 || *d > 30) {
		errs.Add("birthday_remind_days", "От 0 до 30 дней")
	}
	if _, err := time.LoadLocation(f.TimeZone); err != nil || f.TimeZone == "Local" {
		errs.Add("time_zone", "Неизвестный часовой пояс")
	}
	return errs.Err()
}
