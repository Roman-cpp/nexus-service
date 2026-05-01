package config

import "os"

type Config struct {
	Addr       string
	DSN        string
	StorageDir string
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
	storageDir := os.Getenv("STORAGE_DIR")
	if storageDir == "" {
		storageDir = "./uploads"
	}
	return Config{Addr: addr, DSN: dsn, StorageDir: storageDir}
}
