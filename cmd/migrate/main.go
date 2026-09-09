package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"nexus/cmd/migrate/migrations"
)

// defaultDSN собирает postgres DSN из DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME
// (общий Postgres apps-db, см. docker-compose-dev.yml) — тот же подход, что и
// в auth-service/cmd/migrate. Схема pgx5 — то, что регистрирует
// golang-migrate/v4/database/pgx/v5.
func defaultDSN() string {
	u := url.URL{
		Scheme:   "pgx5",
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

func main() {
	dsn := flag.String("dsn", defaultDSN(), "database DSN")
	flag.Parse()

	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		log.Fatalf("migrate source: %v", err)
	}

	m, err := migrate.NewWithSourceInstance("iofs", src, *dsn)
	if err != nil {
		log.Fatalf("migrate init: %v", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatalf("migrate up: %v", err)
	}

	log.Println("migrations applied")
}
