package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"

	"studyai/internal/llm"
)

type Config struct {
	DatabaseURL      string
	JWTSecret        string
	AppEnv           string
	HTTPAddr         string
	CookieSecure     bool
	RateLimitPerHour int
	LLMTimeout       time.Duration
	LLM              llm.Config
}

func Load() (Config, error) {
	// .env необязателен (в CI/проде — переменные окружения)
	_ = godotenv.Load(".env")

	c := Config{
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		AppEnv:           envDefault("APP_ENV", "prod"),
		HTTPAddr:         envDefault("HTTP_ADDR", ":8080"),
		CookieSecure:     envBool("COOKIE_SECURE", false),
		RateLimitPerHour: envInt("RATE_LIMIT_PER_HOUR", 10),
		LLMTimeout:       envDuration("LLM_TIMEOUT", 60*time.Second),
		LLM: llm.Config{
			Provider: os.Getenv("LLM_PROVIDER"),
			APIURL:   os.Getenv("LLM_API_URL"),
			APIKey:   os.Getenv("LLM_API_KEY"),
			Model:    os.Getenv("LLM_MODEL"),
			Timeout:  envDuration("LLM_TIMEOUT", 60*time.Second),
		},
	}

	if c.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if c.JWTSecret == "" {
		return Config{}, errors.New("JWT_SECRET is required")
	}
	if c.LLM.Provider == "" {
		c.LLM.Provider = "fake"
	}
	if c.RateLimitPerHour <= 0 {
		c.RateLimitPerHour = 10
	}
	return c, nil
}

func envDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

// helper для сообщений об ошибках config
func wrap(key string, err error) error { return fmt.Errorf("config %s: %w", key, err) }
