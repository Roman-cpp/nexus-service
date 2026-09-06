package calendar

import (
	"fmt"
	"strings"

	"nexus/pkg/validation"
)

const (
	dateLayout = "2006-01-02"
	minDate    = "1970-01-01"
	maxDate    = "2999-12-31"

	// maxRangeDays защита от выгрузки всей истории одним запросом
	maxRangeDays = 366
)

// UpsertDTO тело сохранения замечания. Пустой текст не трактуется как удаление:
// на пустом поле фронт сам зовет DELETE.
type UpsertDTO struct {
	Text string `field:"text" validate:"required,max=2000" msg:"required=Текст замечания обязателен"`
}

// Normalize вырезает управляющие символы, но сохраняет переводы строк:
// замечание пишется в textarea и бывает многострочным.
func (dto *UpsertDTO) Normalize() {
	dto.Text = strings.TrimSpace(validation.StripControl(dto.Text))
}

func (dto UpsertDTO) Validate() error {
	return validation.Struct(dto)
}

// ParseDate разбирает календарную дату строго в формате YYYY-MM-DD.
// path — имя параметра, в котором дата пришла (date, from, to): оно уходит
// клиенту в details ответа.
func ParseDate(path, raw string) (Date, error) {
	if raw == "" {
		return "", validation.New(path, "Параметр обязателен")
	}

	// datetime разбирает значение через time.Parse, а тот требует нулей
	// в разрядах: 2026-8-2 и 02.08.2026 отсеиваются здесь же, а 2026-02-30 —
	// как несуществующий день месяца
	if err := validation.Var(raw, path, "datetime="+dateLayout); err != nil {
		return "", err
	}
	// сравнение строк: у ISO-дат лексикографический порядок совпадает с хронологическим
	if raw < minDate || raw > maxDate {
		return "", validation.New(path, fmt.Sprintf("Допустимый диапазон дат: %s — %s", minDate, maxDate))
	}

	return Date(raw), nil
}

// ParseRange разбирает границы диапазона выборки. Обе обязательны и включительны.
func ParseRange(rawFrom, rawTo string) (Range, error) {
	from, err := ParseDate("from", rawFrom)
	if err != nil {
		return Range{}, err
	}

	to, err := ParseDate("to", rawTo)
	if err != nil {
		return Range{}, err
	}

	if from > to {
		return Range{}, validation.New("to", "Конец диапазона раньше начала")
	}
	if days := int(to.Time().Sub(from.Time()).Hours()/24) + 1; days > maxRangeDays {
		return Range{}, validation.New("to", fmt.Sprintf("Диапазон не длиннее %d дней", maxRangeDays))
	}

	return Range{From: from, To: to}, nil
}
