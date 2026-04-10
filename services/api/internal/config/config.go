package config

import (
	"os"
	"strconv"
	"strings"
)

// Config holds process configuration from the environment.
type Config struct {
	HTTPAddr           string
	Env                string
	DatabaseURL        string
	OpenAIAPIKey       string
	OpenAIModel        string
	CORSAllowedOrigins []string
}

// Load reads configuration from environment variables with defaults suitable for local dev.
func Load() Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	env := os.Getenv("ENV")
	if env == "" {
		env = "development"
	}
	model := os.Getenv("OPENAI_MODEL")
	if model == "" {
		model = "gpt-4o-mini"
	}
	corsOrigins := os.Getenv("CORS_ALLOWED_ORIGINS")
	var allowed []string
	if corsOrigins != "" {
		for _, o := range strings.Split(corsOrigins, ",") {
			if s := strings.TrimSpace(o); s != "" {
				allowed = append(allowed, s)
			}
		}
	} else {
		allowed = []string{
			"http://localhost:5173",
			"http://127.0.0.1:5173",
			"http://localhost",
			"http://127.0.0.1",
			"http://localhost:80",
			"http://127.0.0.1:80",
		}
	}
	return Config{
		HTTPAddr:           ":" + port,
		Env:                env,
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		OpenAIAPIKey:       os.Getenv("OPENAI_API_KEY"),
		OpenAIModel:        model,
		CORSAllowedOrigins: allowed,
	}
}

// Dev returns true when ENV is development or empty (after Load default).
func (c Config) Dev() bool {
	return c.Env == "development"
}

// ParseUint64 parses s as uint64 or returns default if empty/invalid.
func ParseUint64(s string, def uint64) uint64 {
	if s == "" {
		return def
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return def
	}
	return n
}
