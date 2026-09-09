package config

import (
	"fmt"
	"net/url"
	"os"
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
	}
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
