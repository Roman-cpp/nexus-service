package event

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"nexus/internal/domain/calendar"
	"nexus/pkg/validation"
)

const (
	// maxSpanDays — самое длинное мероприятие в днях, оба края включительно:
	// фестиваль, отпуск. Длиннее
	// это уже не мероприятие, а скорее опечатка в годе.
	maxSpanDays = 366
)

// timePattern HH:MM, 00:00–23:59. Секунд нет: мероприятия так не назначают.
var timePattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// CreateDTO поля нового мероприятия. EndsOn пустой — конец в день начала,
// StartTime пустой — на весь день, Status пустой — «Планирую».
type CreateDTO struct {
	Title     string
	StartsOn  string
	EndsOn    string
	StartTime string
	EndTime   string
	TimeZone  string
	Place     string
	PlaceURL  string
	Note      string
	Status    string
	// Reminders — за сколько минут до начала напомнить.
	Reminders []int
}

// UpdateDTO частичное изменение: nil — поле не передано и не меняется.
// У StartTime/EndTime пустая строка значит «очистить» (весь день).
type UpdateDTO struct {
	Title     *string
	StartsOn  *string
	EndsOn    *string
	StartTime *string
	EndTime   *string
	TimeZone  *string
	Place     *string
	PlaceURL  *string
	Note      *string
	Status    *string
	// Reminders nil — не менять; пустой срез — убрать все напоминания.
	Reminders *[]int
}

// Normalize приводит поля к виду, в котором они хранятся. Заметку не
// тримим: фронт показывает ее длину, и подчистка сервером дала бы
// расхождение с тем, что видит пользователь.
func (dto *CreateDTO) Normalize() {
	dto.Title = normalizeLine(dto.Title)
	dto.StartsOn = strings.TrimSpace(dto.StartsOn)
	dto.EndsOn = strings.TrimSpace(dto.EndsOn)
	dto.StartTime = strings.TrimSpace(dto.StartTime)
	dto.EndTime = strings.TrimSpace(dto.EndTime)
	dto.TimeZone = strings.TrimSpace(dto.TimeZone)
	dto.Place = normalizeLine(dto.Place)
	dto.PlaceURL = strings.TrimSpace(dto.PlaceURL)
	dto.Note = validation.StripControl(dto.Note)
	dto.Status = strings.TrimSpace(dto.Status)
}

func (dto *UpdateDTO) Normalize() {
	trim := func(p *string, fn func(string) string) *string {
		if p == nil {
			return nil
		}
		v := fn(*p)
		return &v
	}
	dto.Title = trim(dto.Title, normalizeLine)
	dto.StartsOn = trim(dto.StartsOn, strings.TrimSpace)
	dto.EndsOn = trim(dto.EndsOn, strings.TrimSpace)
	dto.StartTime = trim(dto.StartTime, strings.TrimSpace)
	dto.EndTime = trim(dto.EndTime, strings.TrimSpace)
	dto.TimeZone = trim(dto.TimeZone, strings.TrimSpace)
	dto.Place = trim(dto.Place, normalizeLine)
	dto.PlaceURL = trim(dto.PlaceURL, strings.TrimSpace)
	dto.Note = trim(dto.Note, validation.StripControl)
	dto.Status = trim(dto.Status, strings.TrimSpace)
}

// IsEmpty: в PATCH не пришло ни одного поля.
func (dto UpdateDTO) IsEmpty() bool {
	return dto.Title == nil && dto.StartsOn == nil && dto.EndsOn == nil &&
		dto.StartTime == nil && dto.EndTime == nil && dto.TimeZone == nil &&
		dto.Place == nil && dto.PlaceURL == nil && dto.Note == nil && dto.Status == nil &&
		dto.Reminders == nil
}

func normalizeLine(s string) string {
	return strings.TrimSpace(validation.StripControl(s))
}

// fields — то, что выражается тегами. Правила про пару полей (конец не
// раньше начала) и про пояс — в Validate руками.
type fields struct {
	Title    string `field:"title" validate:"notblank,max=200" msg:"notblank=Название обязательно"`
	Place    string `field:"place" validate:"max=300"`
	PlaceURL string `field:"place_url" validate:"omitempty,max=2000,http_url"`
	Note     string `field:"note" validate:"max=100000"`
	Status   string `field:"status" validate:"oneof=planned going attended cancelled"`
	TimeZone string `field:"time_zone" validate:"required" msg:"required=Часовой пояс обязателен"`
}

// Validate проверяет мероприятие целиком — и новое, и после Apply. Ошибки
// собираются все сразу: форма подсвечивает каждое неверное поле.
func (e *Event) Validate() error {
	var errs validation.Errors

	if err := validation.Struct(fields{
		Title:    e.Title,
		Place:    e.Place,
		PlaceURL: e.PlaceURL,
		Note:     e.Note,
		Status:   string(e.Status),
		TimeZone: e.TimeZone,
	}); err != nil {
		tagged, ok := err.(validation.Errors)
		if !ok {
			return err
		}
		errs = append(errs, tagged...)
	}

	if e.TimeZone != "" {
		// LoadLocation принимает и "Local" — пояс сервера, а не пользователя.
		if _, err := time.LoadLocation(e.TimeZone); err != nil || e.TimeZone == "Local" {
			errs = append(errs, validation.New("time_zone", "Неизвестный часовой пояс")...)
		}
	}

	startsOK := addDateError(&errs, "starts_on", e.StartsOn)
	// Однодневное мероприятие: конец — копия начала, и неверная дата начала
	// не должна давать вторую ошибку на поле, которое пользователь не трогал.
	endsOK := startsOK
	if e.EndsOn != e.StartsOn {
		endsOK = addDateError(&errs, "ends_on", e.EndsOn)
	}
	if startsOK && endsOK {
		if e.EndsOn < e.StartsOn {
			errs = append(errs, validation.New("ends_on", "Конец раньше начала")...)
		} else if days := int(e.EndsOn.Time().Sub(e.StartsOn.Time()).Hours()/24) + 1; days > maxSpanDays {
			errs = append(errs, validation.New("ends_on", fmt.Sprintf("Мероприятие не длиннее %d дней", maxSpanDays))...)
		}
	}

	startOK := addTimeError(&errs, "start_time", e.StartTime)
	endOK := addTimeError(&errs, "end_time", e.EndTime)
	if endOK && e.EndTime != nil && e.StartTime == nil {
		errs = append(errs, validation.New("end_time", "Время окончания без времени начала")...)
	}
	// В один день конец позже начала; через полночь — это уже другой день,
	// и его надо указать в ends_on.
	if startOK && endOK && e.StartTime != nil && e.EndTime != nil &&
		e.StartsOn == e.EndsOn && *e.EndTime <= *e.StartTime {
		errs = append(errs, validation.New("end_time", "Окончание позже начала")...)
	}

	validateReminders(&errs, e.Reminders)

	if len(errs) > 0 {
		return errs
	}
	return nil
}

// addDateError дописывает ошибку формата даты; true — дата корректна.
func addDateError(errs *validation.Errors, path string, d calendar.Date) bool {
	if _, err := calendar.ParseDate(path, string(d)); err != nil {
		if fe, ok := err.(validation.Errors); ok {
			*errs = append(*errs, fe...)
			return false
		}
		*errs = append(*errs, validation.New(path, "Некорректная дата")...)
		return false
	}
	return true
}

// addTimeError дописывает ошибку формата времени; nil — время не задано, это
// не ошибка.
func addTimeError(errs *validation.Errors, path string, t *string) bool {
	if t == nil || timePattern.MatchString(*t) {
		return true
	}
	*errs = append(*errs, validation.New(path, "Ожидается время в формате ЧЧ:ММ")...)
	return false
}
