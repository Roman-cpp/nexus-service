package wiki

import (
	"sort"
	"strings"
)

// maxDepth ограничивает подъем по цепочке родителей. Цикл в дереве не
// должен возникать — его не пускает IsInside при переносе, — но испорченные
// данные иначе увели бы обход в бесконечный цикл.
const maxDepth = 64

// Children раскладывает плоский список по родителям; ключ "" — корень.
// Соседи упорядочены по position, при равных — по названию: так же их
// показывает дерево на клиенте.
func Children(nodes []Node) map[PageID][]Node {
	out := map[PageID][]Node{}
	for _, n := range nodes {
		out[parentKey(n.ParentID)] = append(out[parentKey(n.ParentID)], n)
	}
	for _, list := range out {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Position != list[j].Position {
				return list[i].Position < list[j].Position
			}
			return strings.ToLower(list[i].Title) < strings.ToLower(list[j].Title)
		})
	}
	return out
}

// IsInside сообщает, лежит ли target внутри страницы id (или совпадает с
// ней). Перенос страницы внутрь собственной ветки замкнул бы ее в кольцо,
// и ветка исчезла бы из дерева, оставшись в базе.
func IsInside(nodes []Node, target *PageID, id PageID) bool {
	parents := make(map[PageID]*PageID, len(nodes))
	for _, n := range nodes {
		parents[n.ID] = n.ParentID
	}
	cursor := target
	for depth := 0; cursor != nil; depth++ {
		if *cursor == id || depth > maxDepth {
			return true
		}
		cursor = parents[*cursor]
	}
	return false
}

// Reorder возвращает порядок соседей после того, как страница id встала на
// место index. siblings — соседи на новом месте в текущем порядке; сама
// страница среди них может быть (перестановка внутри родителя) или нет
// (перенос из другого). index за пределами списка прижимается к краю.
func Reorder(siblings []Node, id PageID, index int) []PageID {
	ids := make([]PageID, 0, len(siblings)+1)
	for _, n := range siblings {
		if n.ID != id {
			ids = append(ids, n.ID)
		}
	}
	index = max(0, min(index, len(ids)))
	ids = append(ids, "")
	copy(ids[index+1:], ids[index:])
	ids[index] = id
	return ids
}

// VaultPaths — путь каждой страницы в хранилище Obsidian без «.md»:
// «Проекты/Nexus». Страница с вложенными становится файлом «Проекты.md» и
// папкой «Проекты/» рядом с ним. Страница, до которой не добраться от
// корня (испорченные данные), в результат не попадает.
func VaultPaths(nodes []Node) map[PageID]string {
	children := Children(nodes)
	out := make(map[PageID]string, len(nodes))
	var walk func(parent PageID, prefix string, depth int)
	walk = func(parent PageID, prefix string, depth int) {
		if depth > maxDepth {
			return
		}
		for _, n := range children[parent] {
			path := prefix + n.Title
			out[n.ID] = path
			walk(n.ID, path+"/", depth+1)
		}
	}
	walk("", "", 0)
	return out
}

func parentKey(id *PageID) PageID {
	if id == nil {
		return ""
	}
	return *id
}
