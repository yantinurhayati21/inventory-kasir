// Package config reads the API settings from environment variables.
package config

import (
	"errors"
	"os"
	"strings"
	"time"
)

type Config struct {
	Env         string
	Port        string
	DatabaseURL string
	JWTSecret   string
	CORSOrigins []string
	SeedDemo    bool
	// DemoResetDaily wipes the database once a day (local time) and seeds it
	// again. Only for a public demo: it drops every table.
	DemoResetDaily bool
	// Timezone of the shop. Daily reports and receipt numbers use the
	// shop's local date, not UTC.
	Timezone string
}

const devSecret = "dev-only-insecure-secret-change-me-please"

func Load() (Config, error) {
	c := Config{
		Env:            get("APP_ENV", "development"),
		Port:           get("PORT", "8081"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		CORSOrigins:    splitList(get("CORS_ORIGINS", "http://localhost:5174")),
		SeedDemo:       get("SEED_DEMO", "true") == "true",
		DemoResetDaily: get("DEMO_RESET_DAILY", "false") == "true",
		Timezone:       get("STORE_TIMEZONE", "Asia/Jakarta"),
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return c, errors.New("STORE_TIMEZONE is not a valid timezone: " + c.Timezone)
	}
	if c.JWTSecret == "" {
		if c.Env == "production" {
			return c, errors.New("JWT_SECRET is required in production")
		}
		c.JWTSecret = devSecret
	}
	if c.Env == "production" && len(c.JWTSecret) < 32 {
		return c, errors.New("JWT_SECRET must be at least 32 characters in production")
	}
	return c, nil
}

func get(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimRight(strings.TrimSpace(part), "/"); p != "" {
			out = append(out, p)
		}
	}
	return out
}
