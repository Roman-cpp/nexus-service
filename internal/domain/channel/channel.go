// Package channel — каналы связи с меткой: телефоны, почты, мессенджеры,
// адреса. Общие для контактов и компаний: правила одни и те же.
package channel

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"nexus/pkg/validation"
)

const (
	MaxChannels  = 20
	MaxAddresses = 10
	maxLabelLen  = 50
)

// Channel — телефон, почта или адрес с меткой («мобильный», «рабочий»...).
// Метка — свободный текст: пользователь пишет и свои («дача»).
type Channel struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// MessengerType — какой мессенджер или соцсеть. От него зависит ссылка,
// которую строит клиент (t.me/…, wa.me/…).
type MessengerType string

const (
	MessengerTelegram  MessengerType = "telegram"
	MessengerWhatsApp  MessengerType = "whatsapp"
	MessengerViber     MessengerType = "viber"
	MessengerSignal    MessengerType = "signal"
	MessengerVK        MessengerType = "vk"
	MessengerInstagram MessengerType = "instagram"
	MessengerOther     MessengerType = "other"
)

var messengerTypes = map[MessengerType]bool{
	MessengerTelegram: true, MessengerWhatsApp: true, MessengerViber: true,
	MessengerSignal: true, MessengerVK: true, MessengerInstagram: true, MessengerOther: true,
}

type Messenger struct {
	Type  MessengerType `json:"type"`
	Value string        `json:"value"`
}

// phonePattern — цифры и привычные разделители. Буквы в номере — почти
// всегда опечатка (или почта не в том поле).
var phonePattern = regexp.MustCompile(`^\+?[0-9()\-.\s]{3,40}$`)

// Line — однострочный ввод: без управляющих символов и пробелов по краям.
func Line(s string) string {
	return strings.TrimSpace(validation.StripControl(s))
}

// Normalize чистит строки и отбрасывает пустые: форма оставляет
// незаполненную строку «+ телефон».
func Normalize(in []Channel) []Channel {
	out := make([]Channel, 0, len(in))
	for _, c := range in {
		c.Label, c.Value = Line(c.Label), Line(c.Value)
		if c.Value != "" {
			out = append(out, c)
		}
	}
	return out
}

func NormalizeMessengers(in []Messenger) []Messenger {
	out := make([]Messenger, 0, len(in))
	for _, m := range in {
		m.Value = Line(m.Value)
		if m.Value != "" {
			out = append(out, m)
		}
	}
	return out
}

// NormalizeTags — без пустых, лишних пробелов и повторов без учета регистра.
func NormalizeTags(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.Join(strings.Fields(Line(t)), " ")
		key := strings.ToLower(t)
		if t != "" && !seen[key] {
			seen[key] = true
			out = append(out, t)
		}
	}
	return out
}

// Errors копит ошибки полей; путь элемента массива — "phones.1", чтобы
// форма подсветила нужную строку.
type Errors struct{ validation.Errors }

func (e *Errors) Add(path, msg string) {
	e.Errors = append(e.Errors, validation.New(path, msg)...)
}

func (e *Errors) Phones(items []Channel) {
	if len(items) > MaxChannels {
		e.Add("phones", fmt.Sprintf("Не больше %d телефонов", MaxChannels))
	}
	for i, p := range items {
		if !phonePattern.MatchString(p.Value) {
			e.Add(fmt.Sprintf("phones.%d", i), "Номер — цифры и знаки + ( ) -")
		}
		if len([]rune(p.Label)) > maxLabelLen {
			e.Add(fmt.Sprintf("phones.%d", i), "Слишком длинная метка")
		}
	}
}

func (e *Errors) Emails(items []Channel) {
	if len(items) > MaxChannels {
		e.Add("emails", fmt.Sprintf("Не больше %d адресов почты", MaxChannels))
	}
	for i, m := range items {
		if a, err := mail.ParseAddress(m.Value); err != nil || a.Address != m.Value || len(m.Value) > 254 {
			e.Add(fmt.Sprintf("emails.%d", i), "Некорректный адрес почты")
		}
		if len([]rune(m.Label)) > maxLabelLen {
			e.Add(fmt.Sprintf("emails.%d", i), "Слишком длинная метка")
		}
	}
}

func (e *Errors) Messengers(items []Messenger) {
	if len(items) > MaxChannels {
		e.Add("messengers", fmt.Sprintf("Не больше %d мессенджеров", MaxChannels))
	}
	for i, m := range items {
		if !messengerTypes[m.Type] {
			e.Add(fmt.Sprintf("messengers.%d", i), "Неизвестный мессенджер")
		}
		if len([]rune(m.Value)) > 200 {
			e.Add(fmt.Sprintf("messengers.%d", i), "Слишком длинное значение")
		}
	}
}

func (e *Errors) Addresses(items []Channel) {
	if len(items) > MaxAddresses {
		e.Add("addresses", fmt.Sprintf("Не больше %d адресов", MaxAddresses))
	}
	for i, a := range items {
		if len([]rune(a.Value)) > 500 || len([]rune(a.Label)) > maxLabelLen {
			e.Add(fmt.Sprintf("addresses.%d", i), "Слишком длинный адрес")
		}
	}
}

func (e *Errors) Tags(tags []string, max, maxLen int) {
	if len(tags) > max {
		e.Add("tags", fmt.Sprintf("Не больше %d тегов", max))
	}
	for _, t := range tags {
		if len([]rune(t)) > maxLen {
			e.Add("tags", fmt.Sprintf("Тег не длиннее %d символов", maxLen))
			return
		}
	}
}

// Err — nil, если ошибок нет (а не пустой срез в интерфейсе error).
func (e *Errors) Err() error {
	if len(e.Errors) == 0 {
		return nil
	}
	return e.Errors
}
