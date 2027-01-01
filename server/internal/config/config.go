// Package config reads settings from the environment. Nothing else may.
package config

import (
	"errors"
	"net"
	"net/url"
	"os"
)

// Config holds everything the server needs to start.
type Config struct {
	Addr        string
	DatabaseURL string
	ReaderURL   string
	// AnthropicKey may be empty. Typed questions are then unavailable, and the rest works.
	AnthropicKey string
	// LimitsSecret signs the visitor cookie and hides network addresses.
	LimitsSecret string
	// SitePassword is the hash of the password that opens the site, or "off". Nobody is let in by a missing setting.
	SitePassword string
	// LangfuseURL may be empty. Nothing is traced then.
	LangfuseURL string
	LangfuseKey string
	WebDir      string
	Version     string
}

// AnthropicKey is the key for the AI service. It may be empty.
func AnthropicKey() string { return os.Getenv("ANTHROPIC_API_KEY") }

// need reads a setting, and adds to errs when it is missing.
func need(errs *[]error, key string) string {
	v := os.Getenv(key)
	if v == "" {
		*errs = append(*errs, errors.New(key+" is not set"))
	}
	return v
}

func or(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// DatabaseURL connects as the owner of the data, to load it.
func DatabaseURL() (string, error) { return databaseURL("unpack", "DB_PASSWORD") }

// ReaderURL connects as the user that can only read the sample data. Answers use this one.
func ReaderURL() (string, error) { return databaseURL("unpack_reader", ReaderPassword) }

// ReaderPassword names the setting that holds the reading user's password.
const ReaderPassword = "READER_PASSWORD"

func databaseURL(user, password string) (string, error) {
	var errs []error
	db := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, need(&errs, password)),
		Host:   net.JoinHostPort(or("DB_HOST", "127.0.0.1"), need(&errs, "DB_PORT")),
		Path:   "unpack",
	}
	return db.String(), errors.Join(errs...)
}

// Load returns an error that names every missing setting.
func Load() (Config, error) {
	db, err := DatabaseURL()
	errs := []error{err}
	reader, err := ReaderURL()
	errs = append(errs, err)
	c := Config{
		Addr:         net.JoinHostPort(or("HOST", "127.0.0.1"), need(&errs, "PORT")),
		DatabaseURL:  db,
		ReaderURL:    reader,
		AnthropicKey: AnthropicKey(),
		LimitsSecret: need(&errs, "LIMITS_SECRET"),
		SitePassword: need(&errs, "SITE_PASSWORD_HASH"),
		WebDir:       need(&errs, "WEB_DIR"),
		Version:      or("VERSION", "dev"),
	}
	if c.LangfuseURL = os.Getenv("LANGFUSE_URL"); c.LangfuseURL != "" {
		c.LangfuseKey = need(&errs, "LANGFUSE_SECRET_KEY")
	}
	return c, errors.Join(errs...)
}
