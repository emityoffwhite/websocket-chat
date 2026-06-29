package config

import "os"

// Config содержит настройки приложения, читаемые из переменных окружения.
type Config struct {
	Port string
}

// Load читает конфигурацию из переменных окружения с разумными значениями по умолчанию.
func Load() Config {
	return Config{
		Port: getEnv("PORT", "8080"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
