package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr string
	DSN  string

	S3Endpoint  string
	S3Region    string
	S3Bucket    string
	S3AccessKey string
	S3SecretKey string
	// S3UsePathStyle — адресация бакета путём (host/bucket/key), а не
	// поддоменом. Нужно почти всем self-hosted S3 (MinIO и т.п.).
	S3UsePathStyle bool

	// VAPID — ключи Web Push. Без обоих уведомления выключены: сервис
	// работает, а клиент прячет их настройку.
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	// VAPIDSubject — контакт для push-сервисов: email или https-URL.
	VAPIDSubject string

	// WikiAttachmentsQuota — сколько байт картинок вики можно одному
	// пользователю во всех его вики. Отдельно от «Диска», у которого квоты нет.
	WikiAttachmentsQuota int64

	// LibraryQuota — сколько байт PDF и обложек библиотеки можно одному
	// пользователю. Тоже отдельно от «Диска».
	LibraryQuota int64

	// MusicQuota — сколько байт аудио и обложек музыки можно одному
	// пользователю. Тоже отдельно от «Диска».
	MusicQuota int64
}

// PushEnabled — заданы ли ключи Web Push.
func (c Config) PushEnabled() bool {
	return c.VAPIDPublicKey != "" && c.VAPIDPrivateKey != ""
}

// Validate отсеивает полузаданный конфиг на старте: один ключ без второго —
// это опечатка в .env, и молча выключать уведомления из-за нее нельзя.
func (c Config) Validate() error {
	if (c.VAPIDPublicKey == "") != (c.VAPIDPrivateKey == "") {
		return fmt.Errorf("VAPID_PUBLIC_KEY и VAPID_PRIVATE_KEY задаются только вместе")
	}
	if c.PushEnabled() && c.VAPIDSubject == "" {
		return fmt.Errorf("VAPID_SUBJECT обязателен вместе с VAPID-ключами (email или https-URL)")
	}
	if c.WikiAttachmentsQuota <= 0 {
		return fmt.Errorf("WIKI_ATTACHMENTS_QUOTA_MB должен быть целым числом мегабайт больше нуля")
	}
	if c.LibraryQuota <= 0 {
		return fmt.Errorf("LIBRARY_QUOTA_MB должен быть целым числом мегабайт больше нуля")
	}
	if c.MusicQuota <= 0 {
		return fmt.Errorf("MUSIC_QUOTA_MB должен быть целым числом мегабайт больше нуля")
	}
	return nil
}

func Load() Config {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	s3Region := os.Getenv("S3_REGION")
	if s3Region == "" {
		// S3-совместимые бэкенды (MinIO) регион не проверяют, но подписи
		// SigV4 он нужен синтаксически — значение по умолчанию произвольное.
		s3Region = "us-east-1"
	}

	return Config{
		Addr: addr,
		DSN:  buildDSN(),

		S3Endpoint:     os.Getenv("S3_ENDPOINT"),
		S3Region:       s3Region,
		S3Bucket:       os.Getenv("S3_BUCKET"),
		S3AccessKey:    os.Getenv("S3_ACCESS_KEY"),
		S3SecretKey:    os.Getenv("S3_SECRET_KEY"),
		S3UsePathStyle: os.Getenv("S3_USE_PATH_STYLE") != "false",

		VAPIDPublicKey:  strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey: strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		// библиотека сама дописывает mailto: к email — принимаем оба вида
		VAPIDSubject: strings.TrimPrefix(strings.TrimSpace(os.Getenv("VAPID_SUBJECT")), "mailto:"),

		WikiAttachmentsQuota: megabytes(getenv("WIKI_ATTACHMENTS_QUOTA_MB", "1024")),
		LibraryQuota:         megabytes(getenv("LIBRARY_QUOTA_MB", "5120")),
		MusicQuota:           megabytes(getenv("MUSIC_QUOTA_MB", "10240")),
	}
}

// megabytes — «1024» в байтах; не число — 0, и Validate остановит старт.
func megabytes(v string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n << 20
}

// buildDSN собирает postgres DSN из DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME
// (общий Postgres apps-db, см. docker-compose-dev.yml) — тот же подход, что и
// в auth-service. url.UserPassword экранирует спецсимволы в пароле.
func buildDSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(getenv("DB_USER", "postgres"), getenv("DB_PASSWORD", "postgres")),
		Host:     fmt.Sprintf("%s:%s", getenv("DB_HOST", "localhost"), getenv("DB_PORT", "5432")),
		Path:     "/" + getenv("DB_NAME", "nexus"),
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
