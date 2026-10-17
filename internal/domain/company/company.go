// Package company — справочник компаний: чем занимаются, как связаться,
// реквизиты, кто там работает (контакты) и журнал взаимодействий.
package company

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"nexus/internal/domain/channel"
	"nexus/pkg/validation"
)

type CompanyID string

// Relation — кем компания приходится пользователю. Пусто — не указано.
type Relation string

var relations = map[Relation]bool{
	"": true, "client": true, "partner": true, "supplier": true,
	"contractor": true, "employer": true, "competitor": true, "other": true,
}

// Requisites — реквизиты для счетов и договоров. Все поля необязательны:
// у иностранной компании или магазина у дома их может и не быть.
type Requisites struct {
	LegalName    string `json:"legal_name"`
	INN          string `json:"inn"`
	KPP          string `json:"kpp"`
	OGRN         string `json:"ogrn"`
	LegalAddress string `json:"legal_address"`
	BankName     string `json:"bank_name"`
	BIK          string `json:"bik"`
	Account      string `json:"account"`
	CorrAccount  string `json:"corr_account"`
}

type Company struct {
	ID          CompanyID           `json:"id"`
	OwnerID     string              `json:"-"`
	Name        string              `json:"name"`
	Website     string              `json:"website"`
	Industry    string              `json:"industry"`
	Description string              `json:"description"`
	Phones      []channel.Channel   `json:"phones"`
	Emails      []channel.Channel   `json:"emails"`
	Messengers  []channel.Messenger `json:"messengers"`
	Addresses   []channel.Channel   `json:"addresses"`
	Tags        []string            `json:"tags"`
	Relation    Relation            `json:"relation"`
	Requisites  Requisites          `json:"requisites"`
	LogoKey     *string             `json:"-"`
	// LogoVersion — 0, если логотипа нет; кладется в адрес картинки.
	LogoVersion int64 `json:"logo_version"`
	// EmployeesCount считается запросом: сколько контактов привязано.
	EmployeesCount int       `json:"employees_count"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Employee — контакт компании в ее карточке: ровно то, что нужно для строки
// списка сотрудников.
type Employee struct {
	ID           string            `json:"id"`
	FirstName    string            `json:"first_name"`
	LastName     string            `json:"last_name"`
	Position     string            `json:"position"`
	Phones       []channel.Channel `json:"phones"`
	Emails       []channel.Channel `json:"emails"`
	PhotoVersion int64             `json:"photo_version"`
}

// Details — компания с сотрудниками: ответ на чтение одной компании.
type Details struct {
	*Company
	Employees []Employee `json:"employees"`
}

// Fields — поля формы компании; PUT заменяет их целиком.
type Fields struct {
	Name        string
	Website     string
	Industry    string
	Description string
	Phones      []channel.Channel
	Emails      []channel.Channel
	Messengers  []channel.Messenger
	Addresses   []channel.Channel
	Tags        []string
	Relation    Relation
	Requisites  Requisites
}

func New(ownerID string, f Fields) *Company {
	now := time.Now().UTC()
	c := &Company{ID: newID(), OwnerID: ownerID, CreatedAt: now, UpdatedAt: now}
	c.assign(f)
	return c
}

// NewNamed — компания с одним названием: так ее заводит форма контакта,
// когда компанию вписали текстом, а в справочнике такой еще нет.
func NewNamed(ownerID, name string) *Company {
	return New(ownerID, Fields{Name: name, Phones: []channel.Channel{}, Emails: []channel.Channel{},
		Messengers: []channel.Messenger{}, Addresses: []channel.Channel{}, Tags: []string{}})
}

func (c *Company) Replace(f Fields) {
	c.assign(f)
	c.UpdatedAt = time.Now().UTC()
}

func (c *Company) assign(f Fields) {
	c.Name, c.Website, c.Industry, c.Description = f.Name, f.Website, f.Industry, f.Description
	c.Phones, c.Emails, c.Messengers, c.Addresses = f.Phones, f.Emails, f.Messengers, f.Addresses
	c.Tags, c.Relation, c.Requisites = f.Tags, f.Relation, f.Requisites
}

func (f *Fields) Normalize() {
	f.Name = channel.Line(f.Name)
	f.Industry = channel.Line(f.Industry)
	f.Description = validation.StripControl(f.Description)
	f.Website = channel.Line(f.Website)
	// «example.com» без схемы — обычная запись сайта; храним рабочую ссылку
	if f.Website != "" && !strings.Contains(f.Website, "://") {
		f.Website = "https://" + f.Website
	}
	f.Phones, f.Emails, f.Addresses = channel.Normalize(f.Phones), channel.Normalize(f.Emails), channel.Normalize(f.Addresses)
	f.Messengers = channel.NormalizeMessengers(f.Messengers)
	f.Tags = channel.NormalizeTags(f.Tags)

	r := &f.Requisites
	r.LegalName, r.LegalAddress, r.BankName = channel.Line(r.LegalName), channel.Line(r.LegalAddress), channel.Line(r.BankName)
	// в номерах пробелы — для удобства чтения, храним без них
	for _, p := range []*string{&r.INN, &r.KPP, &r.OGRN, &r.BIK, &r.Account, &r.CorrAccount} {
		*p = strings.Join(strings.Fields(*p), "")
	}
}

type tagged struct {
	Name         string `field:"name" validate:"notblank,max=200" msg:"notblank=Название обязательно"`
	Industry     string `field:"industry" validate:"max=100"`
	Description  string `field:"description" validate:"max=20000"`
	LegalName    string `field:"requisites.legal_name" validate:"max=300"`
	LegalAddress string `field:"requisites.legal_address" validate:"max=500"`
	BankName     string `field:"requisites.bank_name" validate:"max=200"`
}

func (f Fields) Validate() error {
	errs := &channel.Errors{}
	r := f.Requisites
	if err := validation.Struct(tagged{f.Name, f.Industry, f.Description, r.LegalName, r.LegalAddress, r.BankName}); err != nil {
		tv, ok := err.(validation.Errors)
		if !ok {
			return err
		}
		errs.Errors = append(errs.Errors, tv...)
	}

	if f.Website != "" {
		u, err := url.Parse(f.Website)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(f.Website) > 2000 {
			errs.Add("website", "Ожидается адрес сайта")
		}
	}
	if !relations[f.Relation] {
		errs.Add("relation", "Неизвестный тип отношений")
	}

	errs.Phones(f.Phones)
	errs.Emails(f.Emails)
	errs.Messengers(f.Messengers)
	errs.Addresses(f.Addresses)
	errs.Tags(f.Tags, 20, 50)

	if r.INN != "" && !ValidINN(r.INN) {
		errs.Add("requisites.inn", "ИНН не сходится: 10 цифр у организации, 12 у ИП, проверьте опечатку")
	}
	if r.OGRN != "" && !ValidOGRN(r.OGRN) {
		errs.Add("requisites.ogrn", "ОГРН не сходится: 13 цифр (ОГРНИП — 15), проверьте опечатку")
	}
	if r.KPP != "" && !kppPattern(r.KPP) {
		errs.Add("requisites.kpp", "КПП — 9 знаков")
	}
	if r.BIK != "" && !digitsOf(r.BIK, 9) {
		errs.Add("requisites.bik", "БИК — 9 цифр")
	}
	if r.Account != "" && !digitsOf(r.Account, 20) {
		errs.Add("requisites.account", "Расчетный счет — 20 цифр")
	}
	if r.CorrAccount != "" && !digitsOf(r.CorrAccount, 20) {
		errs.Add("requisites.corr_account", "Корр. счет — 20 цифр")
	}
	return errs.Err()
}

func digitsOf(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// kppPattern: 9 знаков, 5-й и 6-й могут быть заглавными латинскими буквами.
func kppPattern(s string) bool {
	if len(s) != 9 {
		return false
	}
	for i, r := range s {
		isDigit := r >= '0' && r <= '9'
		if !isDigit && !((i == 4 || i == 5) && r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

// ValidINN — длина и контрольные цифры ИНН (ФНС): опечатка в одной цифре
// ловится сразу, а не в банке при оплате счета.
func ValidINN(inn string) bool {
	check := func(weights []int, digits string) int {
		sum := 0
		for i, w := range weights {
			sum += w * int(digits[i]-'0')
		}
		return sum % 11 % 10
	}
	switch {
	case digitsOf(inn, 10):
		return check([]int{2, 4, 10, 3, 5, 9, 4, 6, 8}, inn) == int(inn[9]-'0')
	case digitsOf(inn, 12):
		return check([]int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8}, inn) == int(inn[10]-'0') &&
			check([]int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8}, inn) == int(inn[11]-'0')
	}
	return false
}

// ValidOGRN — контрольная цифра ОГРН (13) и ОГРНИП (15): остаток от деления
// номера без последней цифры на 11 (на 13 у ОГРНИП), взятый по модулю 10.
func ValidOGRN(ogrn string) bool {
	mod := 0
	switch {
	case digitsOf(ogrn, 13):
		mod = 11
	case digitsOf(ogrn, 15):
		mod = 13
	default:
		return false
	}
	rem := 0
	for _, r := range ogrn[:len(ogrn)-1] {
		rem = (rem*10 + int(r-'0')) % mod
	}
	return rem%10 == int(ogrn[len(ogrn)-1]-'0')
}

func newID() CompanyID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return CompanyID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}

var (
	ErrNotFound    = errors.New("company not found")
	ErrNameTaken   = errors.New("company: name taken")
	ErrNoLogo      = errors.New("company: no logo")
	ErrInteraction = errors.New("company: interaction not found")
)
