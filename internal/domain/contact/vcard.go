package contact

import (
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"nexus/internal/domain/channel"
	"nexus/pkg/vcard"
)

/*
 * Контакт ↔ карточка vCard — для выгрузки книги файлом и загрузки обратно.
 *
 * Выгрузка должна восстанавливаться без потерь, поэтому то, чего в vCard
 * нет, пишется своими свойствами X-NEXUS-* (избранное, напоминание о дне
 * рождения, его часовой пояс, мессенджеры с типом). Чужие программы такие
 * свойства пропускают, а остальное — имя, телефоны, почты, адреса, день
 * рождения, фото — читают как обычно.
 *
 * Метки каналов («мобильный», «дача») — свободный текст, а TYPE в vCard
 * знает только несколько слов. Поэтому метка пишется так, как это делают
 * Apple и Google: группа `itemN` и свойство X-ABLabel рядом с каналом.
 */

const (
	propFavorite   = "X-NEXUS-FAVORITE"
	propRemindDays = "X-NEXUS-BIRTHDAY-REMIND"
	propTimeZone   = "X-NEXUS-TIME-ZONE"
	propMessenger  = "X-NEXUS-MESSENGER"
	propLabel      = "X-ABLABEL"
)

// Photo — фото контакта в файле.
type Photo struct {
	Data []byte
	// MIME — image/jpeg или image/png
	MIME string
}

// labelTypes — какие метки понимают как стандартный TYPE и обратно.
var labelTypes = []struct{ label, typ string }{
	{"мобильный", "cell"},
	{"рабочий", "work"},
	{"домашний", "home"},
	{"факс", "fax"},
}

func typeForLabel(label string) string {
	for _, lt := range labelTypes {
		if strings.EqualFold(lt.label, label) {
			return lt.typ
		}
	}
	return ""
}

// ToVCard — контакт в карточке. Фото — уже прочитанное из хранилища, nil —
// фото нет.
func ToVCard(c *Contact, photo *Photo) vcard.Card {
	card := vcard.Card{}
	text := func(name, value string) {
		if value != "" {
			card.Add(vcard.Property{Name: name, Value: vcard.Escape(value)})
		}
	}

	card.Add(vcard.Property{Name: "UID", Value: "urn:uuid:" + string(c.ID)})
	// FN обязателен в 4.0: у контакта без имени это название компании
	card.Add(vcard.Property{Name: "FN", Value: vcard.Escape(c.DisplayName())})
	card.Add(vcard.Property{Name: "N", Value: vcard.Join([]string{c.LastName, c.FirstName, "", "", ""}, ';')})
	if c.Company != "" {
		card.Add(vcard.Property{Name: "ORG", Value: vcard.Escape(c.Company)})
	}
	text("TITLE", c.Position)

	item := 0
	addChannel := func(name string, ch Channel, value string, params map[string][]string) {
		p := vcard.Property{Name: name, Value: value, Params: params}
		if ch.Label != "" {
			if t := typeForLabel(ch.Label); t != "" {
				if p.Params == nil {
					p.Params = map[string][]string{}
				}
				p.Params["TYPE"] = []string{t}
			}
			item++
			p.Group = fmt.Sprintf("item%d", item)
		}
		card.Add(p)
		if ch.Label != "" {
			card.Add(vcard.Property{Group: p.Group, Name: "X-ABLabel", Value: vcard.Escape(ch.Label)})
		}
	}
	for _, ch := range c.Phones {
		addChannel("TEL", ch, vcard.Escape(ch.Value), nil)
	}
	for _, ch := range c.Emails {
		addChannel("EMAIL", ch, vcard.Escape(ch.Value), nil)
	}
	for _, ch := range c.Addresses {
		// адрес у контакта — одна строка: она же и улица, и подпись
		addChannel("ADR", ch,
			vcard.Join([]string{"", "", ch.Value, "", "", "", ""}, ';'),
			map[string][]string{"LABEL": {ch.Value}})
	}
	for _, m := range c.Messengers {
		card.Add(vcard.Property{
			Name:   propMessenger,
			Params: map[string][]string{"TYPE": {string(m.Type)}},
			Value:  vcard.Escape(m.Value),
		})
	}

	if len(c.Tags) > 0 {
		card.Add(vcard.Property{Name: "CATEGORIES", Value: vcard.Join(c.Tags, ',')})
	}
	text("NOTE", c.Note)
	if c.Birthday != nil {
		// в файле — базовый формат RFC 6350: 19900115 или --0115
		bday := strings.ReplaceAll(*c.Birthday, "-", "")
		if strings.HasPrefix(*c.Birthday, "--") {
			bday = "--" + bday
		}
		card.Add(vcard.Property{Name: "BDAY", Value: bday})
	}
	if c.Favorite {
		card.Add(vcard.Property{Name: propFavorite, Value: "true"})
	}
	if c.BirthdayRemindDays != nil {
		card.Add(vcard.Property{Name: propRemindDays, Value: strconv.Itoa(*c.BirthdayRemindDays)})
	}
	card.Add(vcard.Property{Name: propTimeZone, Value: vcard.Escape(c.TimeZone)})
	if photo != nil {
		card.Add(vcard.Property{
			Name:  "PHOTO",
			Value: "data:" + photo.MIME + ";base64," + base64.StdEncoding.EncodeToString(photo.Data),
		})
	}
	return card
}

/* ------------------------------------------------------------------ */
/* Чтение                                                              */
/* ------------------------------------------------------------------ */

// Imported — контакт, прочитанный из карточки. Поля еще не нормализованы
// и не проверены: это делает сервис, как для формы.
type Imported struct {
	// ID — из UID, если там UUID; иначе пусто, и контакт будет новым.
	ID     ContactID
	Fields Fields
	// Photo — байты картинки; nil — фото в карточке нет.
	Photo []byte
}

// Name — как назвать карточку в сообщении об ошибке.
func (im Imported) Name() string {
	c := Contact{FirstName: im.Fields.FirstName, LastName: im.Fields.LastName, Company: im.Fields.Company}
	return c.DisplayName()
}

// ErrBadCard — карточку не удалось прочитать; текст — что именно не так.
var ErrBadCard = errors.New("contact: bad vcard")

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// FromVCard читает контакт из карточки. defaultTZ — пояс напоминаний для
// карточек из чужих программ: в них нашего X-NEXUS-TIME-ZONE нет.
func FromVCard(card vcard.Card, defaultTZ string) (Imported, error) {
	var im Imported
	f := &im.Fields

	if p, ok := card.First("UID"); ok {
		uid := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(vcard.Text(p.Value)), "urn:uuid:"))
		if uuidPattern.MatchString(uid) {
			im.ID = ContactID(uid)
		}
	}

	if p, ok := card.First("N"); ok {
		parts := vcard.Components(p.Value, ';')
		f.LastName = at(parts, 0)
		// второе имя — к имени: «Иван Иванович», отдельного поля нет
		f.FirstName = strings.TrimSpace(at(parts, 1) + " " + at(parts, 2))
	}
	if f.FirstName == "" && f.LastName == "" {
		// карточка без N — бывает у визиток из почтовых программ
		if p, ok := card.First("FN"); ok {
			f.FirstName = vcard.Text(p.Value)
		}
	}
	if p, ok := card.First("ORG"); ok {
		f.Company = at(vcard.Components(p.Value, ';'), 0)
	}
	// компания без имени: FN совпадает с ORG — и именем его не считаем
	if f.Company != "" && f.LastName == "" && strings.EqualFold(strings.TrimSpace(f.FirstName), strings.TrimSpace(f.Company)) {
		f.FirstName = ""
	}
	if p, ok := card.First("TITLE"); ok {
		f.Position = vcard.Text(p.Value)
	}

	for _, p := range card.All("TEL") {
		f.Phones = append(f.Phones, Channel{Label: labelOf(&card, p), Value: strings.TrimPrefix(vcard.Text(p.Value), "tel:")})
	}
	for _, p := range card.All("EMAIL") {
		f.Emails = append(f.Emails, Channel{Label: labelOf(&card, p), Value: strings.TrimPrefix(vcard.Text(p.Value), "mailto:")})
	}
	for _, p := range card.All("ADR") {
		f.Addresses = append(f.Addresses, Channel{Label: labelOf(&card, p), Value: addressOf(p)})
	}
	for _, p := range card.All(propMessenger) {
		f.Messengers = append(f.Messengers, Messenger{Type: messengerType(p.Param("TYPE")), Value: vcard.Text(p.Value)})
	}
	for _, p := range card.All("IMPP") {
		f.Messengers = append(f.Messengers, imppMessenger(p))
	}

	for _, p := range card.All("CATEGORIES") {
		for _, tag := range vcard.Components(p.Value, ',') {
			if tag = strings.TrimSpace(tag); tag != "" {
				f.Tags = append(f.Tags, tag)
			}
		}
	}
	if p, ok := card.First("NOTE"); ok {
		f.Note = vcard.Text(p.Value)
	}

	if p, ok := card.First("BDAY"); ok {
		b, err := birthdayOf(p)
		if err != nil {
			return im, err
		}
		f.Birthday = b
	}
	if p, ok := card.First(propFavorite); ok {
		f.Favorite = strings.EqualFold(strings.TrimSpace(p.Value), "true")
	}
	if p, ok := card.First(propRemindDays); ok {
		d, err := strconv.Atoi(strings.TrimSpace(p.Value))
		if err != nil {
			return im, fmt.Errorf("%w: напоминание о дне рождения — не число", ErrBadCard)
		}
		f.BirthdayRemindDays = &d
	}
	f.TimeZone = defaultTZ
	if p, ok := card.First(propTimeZone); ok {
		f.TimeZone = vcard.Text(p.Value)
	}

	if p, ok := card.First("PHOTO"); ok {
		photo, err := photoOf(p)
		if err != nil {
			return im, err
		}
		im.Photo = photo
	}
	return im, nil
}

func at(parts []string, i int) string {
	if i < len(parts) {
		return strings.TrimSpace(parts[i])
	}
	return ""
}

// labelOf — метка канала: своя из X-ABLabel, иначе по стандартному TYPE.
func labelOf(card *vcard.Card, p vcard.Property) string {
	if l, ok := card.InGroup(p, propLabel); ok {
		label := vcard.Text(l.Value)
		// у Apple стандартные метки записаны как «_$!<Mobile>!$_»
		if strings.HasPrefix(label, "_$!<") && strings.HasSuffix(label, ">!$_") {
			return labelForType(strings.ToLower(label[4 : len(label)-4]))
		}
		return label
	}
	for _, t := range p.Params["TYPE"] {
		if label := labelForType(strings.ToLower(t)); label != "" {
			return label
		}
	}
	return ""
}

func labelForType(t string) string {
	if t == "mobile" || t == "iphone" {
		t = "cell"
	}
	for _, lt := range labelTypes {
		if lt.typ == t {
			return lt.label
		}
	}
	return ""
}

// addressOf — адрес одной строкой: подпись из LABEL, если она есть, иначе
// непустые части ADR через запятую.
func addressOf(p vcard.Property) string {
	if label := strings.TrimSpace(p.Param("LABEL")); label != "" {
		return label
	}
	var parts []string
	for _, part := range vcard.Components(p.Value, ';') {
		if part = strings.TrimSpace(strings.ReplaceAll(part, "\n", ", ")); part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ", ")
}

func messengerType(t string) MessengerType {
	mt := channel.MessengerType(strings.ToLower(strings.TrimSpace(t)))
	switch mt {
	case channel.MessengerTelegram, channel.MessengerWhatsApp, channel.MessengerViber,
		channel.MessengerSignal, channel.MessengerVK, channel.MessengerInstagram:
		return mt
	}
	return MessengerOther
}

// imppMessenger — мессенджер из IMPP чужой программы: сервис из
// X-SERVICE-TYPE или из схемы адреса, сам адрес — без схемы.
func imppMessenger(p vcard.Property) Messenger {
	value := vcard.Text(p.Value)
	service := p.Param("X-SERVICE-TYPE")
	if scheme, rest, ok := strings.Cut(value, ":"); ok && !strings.Contains(scheme, "/") {
		if service == "" {
			service = scheme
		}
		value = rest
	}
	return Messenger{Type: messengerType(service), Value: value}
}

var (
	bdayFull   = regexp.MustCompile(`^(\d{4})-?(\d{2})-?(\d{2})$`)
	bdayNoYear = regexp.MustCompile(`^--(\d{2})-?(\d{2})$`)
)

// birthdayOf — день рождения в нашем виде: YYYY-MM-DD или --MM-DD.
// Время после T отбрасывается; год 1604 — так Apple пишет «год неизвестен».
func birthdayOf(p vcard.Property) (*string, error) {
	raw := strings.TrimSpace(vcard.Text(p.Value))
	if date, _, ok := strings.Cut(raw, "T"); ok {
		raw = date
	}
	var out string
	switch m := bdayFull.FindStringSubmatch(raw); {
	case m != nil && m[1] == "1604":
		out = "--" + m[2] + "-" + m[3]
	case m != nil:
		out = m[1] + "-" + m[2] + "-" + m[3]
	default:
		m := bdayNoYear.FindStringSubmatch(raw)
		if m == nil {
			return nil, fmt.Errorf("%w: день рождения %q не похож на дату", ErrBadCard, raw)
		}
		out = "--" + m[1] + "-" + m[2]
	}
	return &out, nil
}

// photoOf — байты фото: data URI 4.0 или base64 из 3.0 (ENCODING=b).
// Фото по ссылке не скачивается: сервис не ходит по чужим адресам.
func photoOf(p vcard.Property) ([]byte, error) {
	value := strings.Join(strings.Fields(p.Value), "")
	if rest, ok := strings.CutPrefix(value, "data:"); ok {
		meta, data, found := strings.Cut(rest, ",")
		if !found || !strings.HasSuffix(meta, ";base64") {
			return nil, fmt.Errorf("%w: фото не в base64", ErrBadCard)
		}
		value = data
	} else if enc := strings.ToLower(p.Param("ENCODING")); enc != "b" && enc != "base64" {
		return nil, nil
	}
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("%w: фото не читается", ErrBadCard)
	}
	return data, nil
}
