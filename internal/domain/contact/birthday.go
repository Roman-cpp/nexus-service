package contact

import (
	"errors"
	"fmt"
	"time"
)

// birthdayHour — во сколько по поясу контакта приходит напоминание.
const birthdayHour = 9

var errBadBirthday = errors.New("contact: bad birthday")

// ParseBirthday разбирает 'YYYY-MM-DD' или '--MM-DD'. year 0 — год неизвестен.
// 29 февраля без года допустимо: такие люди есть, и праздник у них есть.
func ParseBirthday(s string) (year int, month time.Month, day int, err error) {
	if len(s) == 7 && s[:2] == "--" {
		t, err := time.Parse("2006-01-02", "2000"+s[1:]) // 2000 — високосный
		if err != nil {
			return 0, 0, 0, errBadBirthday
		}
		return 0, t.Month(), t.Day(), nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Year() < 1900 || t.After(time.Now()) {
		return 0, 0, 0, errBadBirthday
	}
	return t.Year(), t.Month(), t.Day(), nil
}

// dateIn — день рождения в году year. 29 февраля в невисокосный год
// празднуется 28-го: 1 марта — уже «опоздали».
func dateIn(year int, month time.Month, day int, loc *time.Location) time.Time {
	if month == time.February && day == 29 && !isLeap(year) {
		day = 28
	}
	return time.Date(year, month, day, 0, 0, 0, 0, loc)
}

func isLeap(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

// NextBirthdayReminder — ближайший после now момент напоминания: в 09:00 по
// поясу контакта, за BirthdayRemindDays до дня рождения. nil — напоминать не
// о чем (нет даты или напоминание выключено).
func (c *Contact) NextBirthdayReminder(now time.Time) (*time.Time, error) {
	if c.Birthday == nil || c.BirthdayRemindDays == nil {
		return nil, nil
	}
	_, month, day, err := ParseBirthday(*c.Birthday)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(c.TimeZone)
	if err != nil {
		return nil, fmt.Errorf("contact %s: time zone %q: %w", c.ID, c.TimeZone, err)
	}

	local := now.In(loc)
	for year := local.Year(); year <= local.Year()+1; year++ {
		fire := dateIn(year, month, day, loc).
			AddDate(0, 0, -*c.BirthdayRemindDays).
			Add(birthdayHour * time.Hour)
		if fire.After(now) {
			utc := fire.UTC()
			return &utc, nil
		}
	}
	// до следующего года не дотянулись быть не может, но и паниковать незачем
	return nil, nil
}

// Occurrence — день рождения, попадающий в диапазон календаря.
type Occurrence struct {
	ContactID ContactID `json:"contact_id"`
	Name      string    `json:"name"`
	Date      string    `json:"date"`
	// Turns — сколько исполняется; nil, если год рождения неизвестен.
	Turns        *int  `json:"turns"`
	PhotoVersion int64 `json:"photo_version"`
}

// Occurrences — дни рождения контакта в диапазоне [from, to] включительно
// (даты 'YYYY-MM-DD'). Диапазон календаря — до полутора месяцев, но может
// перевалить через Новый год, поэтому годы перебираются.
func (c *Contact) Occurrences(from, to time.Time) []Occurrence {
	if c.Birthday == nil {
		return nil
	}
	birthYear, month, day, err := ParseBirthday(*c.Birthday)
	if err != nil {
		return nil
	}

	var out []Occurrence
	for year := from.Year(); year <= to.Year(); year++ {
		d := dateIn(year, month, day, time.UTC)
		if d.Before(from) || d.After(to) || (birthYear != 0 && year < birthYear) {
			continue
		}
		o := Occurrence{
			ContactID:    c.ID,
			Name:         c.DisplayName(),
			Date:         d.Format("2006-01-02"),
			PhotoVersion: c.PhotoVersion,
		}
		if birthYear != 0 {
			turns := year - birthYear
			o.Turns = &turns
		}
		out = append(out, o)
	}
	return out
}

// DueBirthday — напоминание о дне рождения, которое пора отправить.
type DueBirthday struct {
	Contact *Contact
	FireAt  time.Time
}
