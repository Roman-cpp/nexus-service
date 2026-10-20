package contact

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"nexus/pkg/vcard"
)

// Выгрузка и загрузка обратно не теряют ни одного поля формы.
func TestVCardRoundTrip(t *testing.T) {
	c := &Contact{
		ID:        "0f8fad5b-d9cb-469f-a165-70867728950e",
		FirstName: "Иван",
		LastName:  "Петров; мл.",
		Company:   "ООО «Ромашка», филиал",
		Position:  "Инженер",
		Phones: []Channel{
			{Label: "мобильный", Value: "+7 999 123-45-67"},
			{Label: "дача", Value: "8 (495) 000-00-00"},
			{Value: "112"},
		},
		Emails:             []Channel{{Label: "рабочий", Value: "ivan@example.com"}},
		Messengers:         []Messenger{{Type: MessengerTelegram, Value: "@ivan"}, {Type: MessengerOther, Value: "skype:ivan"}},
		Addresses:          []Channel{{Label: "домашний", Value: "Москва, ул. Ленина, д. 1; кв. 2"}},
		Tags:               []string{"работа", "важно, срочно"},
		Note:               "Первая строка\nвторая: с двоеточием, запятой; и точкой с запятой \\ слэшем",
		Favorite:           true,
		Birthday:           ptr("--03-08"),
		BirthdayRemindDays: ptr(3),
		TimeZone:           "Europe/Moscow",
	}
	photo := &Photo{Data: []byte{0xff, 0xd8, 0xff, 1, 2, 3}, MIME: "image/jpeg"}

	var buf bytes.Buffer
	if err := vcard.Write(&buf, []vcard.Card{ToVCard(c, photo)}); err != nil {
		t.Fatal(err)
	}
	cards, err := vcard.Parse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	im, err := FromVCard(cards[0], "UTC")
	if err != nil {
		t.Fatal(err)
	}

	want := Fields{
		FirstName: c.FirstName, LastName: c.LastName, Company: c.Company, Position: c.Position,
		Phones: c.Phones, Emails: c.Emails, Messengers: c.Messengers, Addresses: c.Addresses,
		Tags: c.Tags, Note: c.Note, Favorite: true, Birthday: c.Birthday,
		BirthdayRemindDays: c.BirthdayRemindDays, TimeZone: c.TimeZone,
	}
	if !reflect.DeepEqual(im.Fields, want) {
		t.Errorf("поля разошлись:\n got %+v\nwant %+v", im.Fields, want)
	}
	if im.ID != c.ID {
		t.Errorf("id = %q", im.ID)
	}
	if !bytes.Equal(im.Photo, photo.Data) {
		t.Errorf("фото разошлось")
	}
}

// Карточка контакта-компании: FN совпадает с ORG и именем не становится.
func TestVCardCompanyOnly(t *testing.T) {
	c := &Contact{ID: "0f8fad5b-d9cb-469f-a165-70867728950e", Company: "Ромашка", TimeZone: "UTC"}
	var buf bytes.Buffer
	_ = vcard.Write(&buf, []vcard.Card{ToVCard(c, nil)})
	cards, _ := vcard.Parse(&buf)
	im, err := FromVCard(cards[0], "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if im.Fields.FirstName != "" || im.Fields.Company != "Ромашка" {
		t.Errorf("поля = %+v", im.Fields)
	}
}

// Карточки из телефона и iCloud: свои метки Apple, TYPE, IMPP, фото 3.0,
// день рождения без года и пояс по умолчанию.
func TestVCardForeign(t *testing.T) {
	src := strings.Join([]string{
		"BEGIN:VCARD",
		"VERSION:3.0",
		"N:Сидорова;Анна;Петровна;;",
		"FN:Анна Сидорова",
		"UID:не-uuid",
		"item1.TEL;type=CELL;type=VOICE;type=pref:+7 900 000-00-00",
		"item1.X-ABLabel:_$!<Mobile>!$_",
		"TEL;TYPE=WORK:+7 495 111-11-11",
		"EMAIL;TYPE=INTERNET:anna@example.com",
		"ADR;TYPE=HOME:;;ул. Мира, 5;Казань;;420000;Россия",
		"IMPP;X-SERVICE-TYPE=Telegram:x-apple:anna_s",
		"BDAY;X-APPLE-OMIT-YEAR=1604:1604-07-15",
		"CATEGORIES:друзья,спорт",
		"PHOTO;ENCODING=b;TYPE=JPEG:/9j/AQID",
		"END:VCARD",
	}, "\r\n")
	cards, err := vcard.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	im, err := FromVCard(cards[0], "Asia/Yekaterinburg")
	if err != nil {
		t.Fatal(err)
	}
	f := im.Fields
	switch {
	case im.ID != "":
		t.Errorf("не-UUID стал id: %q", im.ID)
	case f.FirstName != "Анна Петровна" || f.LastName != "Сидорова":
		t.Errorf("имя = %q %q", f.FirstName, f.LastName)
	case len(f.Phones) != 2 || f.Phones[0].Label != "мобильный" || f.Phones[1].Label != "рабочий":
		t.Errorf("телефоны = %+v", f.Phones)
	case f.Addresses[0].Value != "ул. Мира, 5, Казань, 420000, Россия":
		t.Errorf("адрес = %q", f.Addresses[0].Value)
	case len(f.Messengers) != 1 || f.Messengers[0] != (Messenger{Type: MessengerTelegram, Value: "anna_s"}):
		t.Errorf("мессенджеры = %+v", f.Messengers)
	case f.Birthday == nil || *f.Birthday != "--07-15":
		t.Errorf("день рождения = %v", f.Birthday)
	case f.TimeZone != "Asia/Yekaterinburg":
		t.Errorf("пояс = %q", f.TimeZone)
	case !reflect.DeepEqual(f.Tags, []string{"друзья", "спорт"}):
		t.Errorf("теги = %q", f.Tags)
	case !bytes.Equal(im.Photo, []byte{0xff, 0xd8, 0xff, 1, 2, 3}):
		t.Errorf("фото = %v", im.Photo)
	}
}

func TestVCardBadBirthday(t *testing.T) {
	cards, _ := vcard.Parse(strings.NewReader("BEGIN:VCARD\nFN:a\nBDAY:вчера\nEND:VCARD\n"))
	if _, err := FromVCard(cards[0], "UTC"); err == nil {
		t.Error("ожидалась ошибка дня рождения")
	}
}
