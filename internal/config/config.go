package config

import (
	"os"
	_ "time/tzdata"
)

type Config struct {
	DBDSN         string
	AppAddr       string
	SessionSecret string
}

func Load() *Config {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "root:@tcp(127.0.0.1:3306)/penggajian?parseTime=true&loc=Asia%2FJakarta&timeout=5s"
	}

	addr := os.Getenv("APP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	secret := os.Getenv("SESSION_SECRET")
	if secret == "" {
		secret = "mitra-jaya-secret-key-32-bytes-long!!"
	}

	return &Config{
		DBDSN:         dsn,
		AppAddr:       addr,
		SessionSecret: secret,
	}
}
