// Package config reads the server's settings from environment variables.
package config

import (
	"errors"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Config holds every setting the server needs to start.
//
// Go idea: a struct is a group of named values. A name that starts with a
// capital letter can be used by other packages.
type Config struct {
	Port         string
	Database     *pgxpool.Config
	JWTSecret    []byte
	ResendAPIKey string
	EmailFrom    string
	APIDocs      bool // true shows the Swagger page

	GoogleClientIDs []string // empty: Google sign-in is off
}

// Load reads the settings and checks them.
//
// Go idea: a function can return two values. By habit the last one is an
// error, which is nil when everything went well.
func Load() (Config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is missing: see .env.example")
	}

	database, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// err is left out on purpose: it repeats parts of the address, which
		// holds a password.
		return Config{}, errors.New("DATABASE_URL is not a valid database address: see .env.example")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if len(jwtSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET is missing or shorter than 32 characters: see .env.example")
	}
	resendAPIKey := os.Getenv("RESEND_API_KEY")
	if resendAPIKey == "" {
		return Config{}, errors.New("RESEND_API_KEY is missing: see .env.example")
	}
	emailFrom := os.Getenv("EMAIL_FROM")
	if emailFrom == "" {
		return Config{}, errors.New("EMAIL_FROM is missing: see .env.example")
	}

	// An empty ID is skipped, so a stray comma can't switch Google sign-in on.
	var googleClientIDs []string
	for _, id := range strings.Split(os.Getenv("GOOGLE_CLIENT_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			googleClientIDs = append(googleClientIDs, id)
		}
	}

	return Config{
		Port:         port,
		Database:     database,
		JWTSecret:    []byte(jwtSecret),
		ResendAPIKey: resendAPIKey,
		EmailFrom:    emailFrom,
		APIDocs:      os.Getenv("API_DOCS") == "true",

		GoogleClientIDs: googleClientIDs,
	}, nil
}
