package fileshare

import (
	"mime"
	"path/filepath"
	"strings"
)

// Типы, которые безопасно отдавать inline. Всё остальное — только
// attachment: HTML и SVG исполняют скрипты на origin API, то есть
// превью произвольной загрузки было бы stored XSS.
//
// image/svg+xml здесь намеренно нет. Если SVG понадобится — только через
// Content-Security-Policy: sandbox и отдельным решением.
var inlineTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true,
	"image/webp": true, "image/avif": true, "image/bmp": true,
	"application/pdf": true,
	"text/plain":      true,
	"text/markdown":   true,
	"video/mp4":       true, "video/webm": true,
	"audio/mpeg": true, "audio/ogg": true, "audio/wav": true,
}

// Тип по расширению — запасной путь для файлов, у которых браузер при
// загрузке не проставил ничего осмысленного. Так бывает при drag-n-drop из
// архива и почти всегда для `.md`. Значения — только из inlineTypes, то есть
// расширение может уточнить неизвестный тип, но не расширить белый список.
var inlineTypesByExtension = map[string]string{
	".png":      "image/png",
	".jpg":      "image/jpeg",
	".jpeg":     "image/jpeg",
	".gif":      "image/gif",
	".webp":     "image/webp",
	".avif":     "image/avif",
	".bmp":      "image/bmp",
	".pdf":      "application/pdf",
	".txt":      "text/plain",
	".log":      "text/plain",
	".md":       "text/markdown",
	".markdown": "text/markdown",
	".mp4":      "video/mp4",
	".webm":     "video/webm",
	".mp3":      "audio/mpeg",
	".ogg":      "audio/ogg",
	".wav":      "audio/wav",
}

// ResolveInlineType возвращает MIME-тип, с которым содержимое можно отдать
// inline, и false — если превью для такого файла не поддерживается.
//
// Возвращается именно тип, а не только признак: заявленный при загрузке
// content_type мы отдаём в заголовке не как есть, а сведённым к записи из
// белого списка — параметры (charset, boundary) отбрасываются, а
// нераспознанный тип заменяется на восстановленный по расширению.
func ResolveInlineType(fileName, contentType string) (string, bool) {
	base, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		// Битый заголовок — это отсутствие информации, а не запрет:
		// проверку продолжаем по расширению.
		base = ""
	}
	base = strings.ToLower(strings.TrimSpace(base))

	if inlineTypes[base] {
		return base, true
	}

	// Уточняем расширением только неизвестный тип. Заявленный text/html
	// расширением `.png` не «исправляется» — файл просто не превьюабелен.
	if base != "" && base != "application/octet-stream" {
		return "", false
	}

	byExt, ok := inlineTypesByExtension[strings.ToLower(filepath.Ext(fileName))]
	if !ok {
		return "", false
	}
	return byExt, true
}
