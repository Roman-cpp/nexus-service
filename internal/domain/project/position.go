package project

import "nexus/pkg/validation"

// Slot элемент упорядоченного списка: тема среди тем или задача внутри темы.
type Slot[ID comparable] struct {
	ID       ID
	Position int
}

// Placement новое место перемещаемого элемента. Renumber не пуст, когда
// между соседями не осталось свободной позиции: тогда весь список, включая
// перемещаемый элемент, получает позиции заново с шагом PositionStep.
type Placement[ID comparable] struct {
	Position int
	Renumber []Slot[ID]
}

// Place ставит moved сразу после after (nil — в начало списка). siblings —
// соседи по порядку; moved среди них может быть, он не учитывается. Позиция
// берется посередине между соседями, а при перестановке вплотную — список
// перенумеровывается, чтобы место появилось снова.
func Place[ID comparable](siblings []Slot[ID], moved ID, after *ID) (Placement[ID], error) {
	list := make([]Slot[ID], 0, len(siblings))
	for _, s := range siblings {
		if s.ID != moved {
			list = append(list, s)
		}
	}

	// index — куда встает moved в list
	index := 0
	if after != nil {
		index = -1
		for i, s := range list {
			if s.ID == *after {
				index = i + 1
				break
			}
		}
		if index < 0 {
			return Placement[ID]{}, validation.New("after_id", "Соседа с таким id в списке нет")
		}
	}

	if pos, ok := between(list, index); ok {
		return Placement[ID]{Position: pos}, nil
	}

	renumber := make([]Slot[ID], 0, len(list)+1)
	for i, s := range list {
		if i == index {
			renumber = append(renumber, Slot[ID]{ID: moved})
		}
		renumber = append(renumber, s)
	}
	if index == len(list) {
		renumber = append(renumber, Slot[ID]{ID: moved})
	}
	var pos int
	for i := range renumber {
		renumber[i].Position = (i + 1) * PositionStep
		if renumber[i].ID == moved {
			pos = renumber[i].Position
		}
	}
	return Placement[ID]{Position: pos, Renumber: renumber}, nil
}

// between свободная позиция перед list[index]: в конце — на шаг дальше
// последнего, иначе посередине между соседями (перед первым — между нулем
// и им). false — места нет.
func between[ID comparable](list []Slot[ID], index int) (int, bool) {
	if index == len(list) {
		if len(list) == 0 {
			return PositionStep, true
		}
		return list[len(list)-1].Position + PositionStep, true
	}
	lo := 0
	if index > 0 {
		lo = list[index-1].Position
	}
	hi := list[index].Position
	if hi-lo < 2 {
		return 0, false
	}
	return lo + (hi-lo)/2, true
}
