package config

import "os"

type Config struct {
	Addr string
	DSN  string
}

func Load() Config {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	dsn := os.Getenv("DSN")
	if dsn == "" {
		dsn = "./nexus.sqlite"
	}
	return Config{Addr: addr, DSN: dsn}
}
