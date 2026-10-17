package company

import (
	"crypto/rand"
	"fmt"
	"time"

	"nexus/internal/domain/calendar"
	"nexus/internal/domain/channel"
	"nexus/pkg/validation"
)

type InteractionID string

// InteractionKind — что это было.
type InteractionKind string

var interactionKinds = map[InteractionKind]bool{
	"call": true, "meeting": true, "email": true, "message": true, "note": true,
}

// Interaction — запись журнала: «12.10 — звонок, обсудили цены». День —
// строкой, как у мероприятий; ContactID — с кем (необязательно).
type Interaction struct {
	ID         InteractionID   `json:"id"`
	CompanyID  CompanyID       `json:"company_id"`
	OwnerID    string          `json:"-"`
	HappenedOn calendar.Date   `json:"happened_on"`
	Kind       InteractionKind `json:"kind"`
	Text       string          `json:"text"`
	ContactID  *string         `json:"contact_id"`
	// ContactName подставляет хранилище — для подписи «с кем».
	ContactName string    `json:"contact_name"`
	CreatedAt   time.Time `json:"created_at"`
}

type InteractionFields struct {
	HappenedOn string
	Kind       string
	Text       string
	ContactID  *string
}

func (f *InteractionFields) Normalize() {
	f.HappenedOn = channel.Line(f.HappenedOn)
	f.Kind = channel.Line(f.Kind)
	f.Text = validation.StripControl(f.Text)
	if f.ContactID != nil && channel.Line(*f.ContactID) == "" {
		f.ContactID = nil
	}
}

type interactionTagged struct {
	Text string `field:"text" validate:"notblank,max=5000" msg:"notblank=Опишите, что было"`
}

func (f InteractionFields) Validate() error {
	errs := &channel.Errors{}
	if err := validation.Struct(interactionTagged{f.Text}); err != nil {
		tv, ok := err.(validation.Errors)
		if !ok {
			return err
		}
		errs.Errors = append(errs.Errors, tv...)
	}
	if _, err := calendar.ParseDate("happened_on", f.HappenedOn); err != nil {
		errs.Add("happened_on", "Дата — ГГГГ-ММ-ДД")
	}
	if !interactionKinds[InteractionKind(f.Kind)] {
		errs.Add("kind", "Допустимые значения: call, meeting, email, message, note")
	}
	if f.ContactID != nil {
		if err := validation.Var(*f.ContactID, "contact_id", "uuid"); err != nil {
			errs.Add("contact_id", "Некорректный контакт")
		}
	}
	return errs.Err()
}

func NewInteraction(ownerID string, companyID CompanyID, f InteractionFields) *Interaction {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return &Interaction{
		ID:         InteractionID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])),
		CompanyID:  companyID,
		OwnerID:    ownerID,
		HappenedOn: calendar.Date(f.HappenedOn),
		Kind:       InteractionKind(f.Kind),
		Text:       f.Text,
		ContactID:  f.ContactID,
		CreatedAt:  time.Now().UTC(),
	}
}

func (i *Interaction) Replace(f InteractionFields) {
	i.HappenedOn = calendar.Date(f.HappenedOn)
	i.Kind = InteractionKind(f.Kind)
	i.Text = f.Text
	i.ContactID = f.ContactID
}
