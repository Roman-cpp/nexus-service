package service

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // декодеры для проверки загруженных картинок
	_ "image/png"
	"io"
)

const (
	// maxImageBytes — фото контакта и логотип клиент заранее ужимает до
	// 512×512, так что 3 МБ — запас для загрузки без обработки, а не норма.
	maxImageBytes = 3 << 20
	maxImageSide  = 4096
)

// readImage читает загруженную картинку и проверяет ее по содержимому, а не
// по заголовку запроса: в хранилище не должно попасть ничего, кроме JPEG и
// PNG разумного размера. problem — что не так, для пользователя; err —
// сбой чтения.
func readImage(r io.Reader) (data []byte, format, problem string, err error) {
	data, err = io.ReadAll(io.LimitReader(r, maxImageBytes+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(data) > maxImageBytes {
		return nil, "", fmt.Sprintf("больше %d МБ", maxImageBytes>>20), nil
	}
	cfg, format, decodeErr := image.DecodeConfig(bytes.NewReader(data))
	if decodeErr != nil || (format != "jpeg" && format != "png") {
		return nil, "", "нужен JPEG или PNG", nil
	}
	if cfg.Width > maxImageSide || cfg.Height > maxImageSide {
		return nil, "", fmt.Sprintf("больше %d пикселей по стороне", maxImageSide), nil
	}
	return data, format, "", nil
}

// imageContentType — по расширению ключа, которое выбрано по содержимому.
func imageContentType(key string) string {
	if len(key) > 4 && key[len(key)-4:] == ".png" {
		return "image/png"
	}
	return "image/jpeg"
}
