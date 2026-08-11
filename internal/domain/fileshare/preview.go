package fileshare

import (
	"bytes"
	"mime"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Двоичные типы, которые безопасно отдавать inline как есть. Всё остальное
// либо уходит текстом (см. DetectTextCharset), либо только attachment: HTML и
// SVG исполняют скрипты на origin API, то есть отдать их с родным типом
// значило бы получить stored XSS.
//
// image/svg+xml здесь намеренно нет. Отрисовать SVG можно только через
// Content-Security-Policy: sandbox и отдельным решением; до тех пор он
// показывается исходным текстом, как и любой другой размеченный файл.
//
// Текстовых типов в списке тоже нет: text/plain и text/markdown раньше стояли
// здесь, но текст теперь проходит общим путём — так он получает разобранную
// кодировку в заголовке, а не отдаётся как попало.
var inlineTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true,
	"image/webp": true, "image/avif": true, "image/bmp": true,
	"application/pdf": true,
	"video/mp4":       true, "video/webm": true,
	"audio/mpeg": true, "audio/ogg": true, "audio/wav": true,
}

// Тип по расширению — запасной путь для файлов, у которых браузер при
// загрузке не проставил ничего осмысленного. Так бывает при drag-n-drop из
// архива. Значения — только из inlineTypes, то есть расширение может уточнить
// неизвестный тип, но не расширить белый список.
var inlineTypesByExtension = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".bmp":  "image/bmp",
	".pdf":  "application/pdf",
	".mp4":  "video/mp4",
	".webm": "video/webm",
	".mp3":  "audio/mpeg",
	".ogg":  "audio/ogg",
	".wav":  "audio/wav",
}

// ResolveInlineType возвращает MIME-тип, с которым двоичное содержимое можно
// отдать inline, и false — если такого типа в белом списке нет. False не
// означает отказ в превью: содержимое ещё может оказаться текстом, это
// решает DetectTextCharset по самим байтам.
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
	// расширением `.png` не «исправляется» — картинкой такой файл не станет.
	if base != "" && base != "application/octet-stream" {
		return "", false
	}

	byExt, ok := inlineTypesByExtension[strings.ToLower(filepath.Ext(fileName))]
	if !ok {
		return "", false
	}
	return byExt, true
}

// TextSampleSize — сколько байт читаем на пробу. 8 КБ хватает, чтобы поймать
// двоичное содержимое: заголовки форматов лежат в самом начале файла.
const TextSampleSize = 8 << 10

// Метки кодировок в том виде, в каком их понимают и заголовок Content-Type,
// и TextDecoder на клиенте.
const (
	CharsetUTF8    = "utf-8"
	CharsetCP1251  = "windows-1251"
	CharsetUTF16LE = "utf-16le"
	CharsetUTF16BE = "utf-16be"
)

// Доля управляющих байтов, после которой содержимое считается двоичным.
// Чистый текст их почти не содержит, а в сжатых и исполняемых файлах они
// идут сплошь; порог отделяет одно от другого с большим запасом.
const maxControlRatio = 10

// DetectTextCharset решает, можно ли показать выборку как текст, и с какой
// меткой кодировки её отдавать. Это ровно тот критерий, по которому файл
// «открывается в блокноте»: тип, заявленный при загрузке, здесь не участвует
// вовсе — браузер проставляет его как придётся, а байты не врут.
//
// Отдавать текст всегда следует как text/plain, каким бы ни было исходное
// имя и заявленный тип: вместе с X-Content-Type-Options: nosniff это гасит
// и HTML, и SVG — браузер покажет их исходником, а не исполнит.
func DetectTextCharset(sample []byte) (string, bool) {
	// Пустой файл показывать не на что, но и отказывать не за что:
	// модалка сама скажет «файл пуст».
	if len(sample) == 0 {
		return CharsetUTF8, true
	}

	// BOM ставят ровно для того, чтобы не гадать, — верим ему.
	switch {
	case bytes.HasPrefix(sample, []byte{0xEF, 0xBB, 0xBF}):
		return CharsetUTF8, true
	case bytes.HasPrefix(sample, []byte{0xFF, 0xFE}):
		return CharsetUTF16LE, true
	case bytes.HasPrefix(sample, []byte{0xFE, 0xFF}):
		return CharsetUTF16BE, true
	}

	// Нулевой байт — вернейший признак двоичного содержимого: в тексте его
	// не бывает. Заодно отсекается UTF-16 без BOM, но его от произвольного
	// двоичного файла всё равно не отличить.
	if bytes.IndexByte(sample, 0) != -1 {
		return "", false
	}

	if controlRatio(sample) > maxControlRatio {
		return "", false
	}

	if utf8.Valid(trimPartialRune(sample)) {
		return CharsetUTF8, true
	}

	// Не UTF-8, но и не двоичное — значит однобайтовая кодировка. Для
	// кириллицы это практически всегда windows-1251; ошибиться здесь не
	// страшно, содержимое всё равно показывается, просто буквами другого
	// алфавита.
	return CharsetCP1251, true
}

// controlRatio считает долю (в процентах) управляющих байтов. Привычные для
// текста разделители не в счёт, как и ESC: им расцвечены логи, которые
// показывать как раз хочется.
func controlRatio(sample []byte) int {
	control := 0
	for _, b := range sample {
		switch b {
		case '\t', '\n', '\r', '\v', '\f', '\b', 0x1B:
			continue
		}
		if b < 0x20 || b == 0x7F {
			control++
		}
	}
	return control * 100 / len(sample)
}

// trimPartialRune отбрасывает символ, разрубленный границей выборки. Без
// этого обрывок делал бы выборку невалидным UTF-8, и файл уезжал бы в
// windows-1251 из-за одной случайной буквы на 8-килобайтной границе.
func trimPartialRune(sample []byte) []byte {
	for i := len(sample) - 1; i >= 0 && i >= len(sample)-utf8.UTFMax; i-- {
		if !utf8.RuneStart(sample[i]) {
			continue
		}
		// Начало символа найдено: если хвост от него неполон — срезаем его,
		// целый оставляем на месте.
		if utf8.Valid(sample[i:]) {
			return sample
		}
		return sample[:i]
	}
	return sample
}
