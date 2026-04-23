package main

import (
	"flag"
	"log"

	"nexus/cmd/migrate/migrations"
	"nexus/internal/repository/sqlite"
)

func main() {
	dsn := flag.String("dsn", "./nexus.sqlite", "path to SQLite database file")
	flag.Parse()

	db, err := sqlite.NewDB(*dsn)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer db.Close()

	if migrations.ClipboardMigration(db) == nil {
		log.Fatal("clipboard migration failed")
	}

	log.Println("migrations applied")
}
