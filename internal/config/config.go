// Package config reads the server's settings from environment variables.
package config

import (
	"errors"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Config holds every setting the server needs to start.
//
// Go idea: a struct is a group of named values. A name that starts with a
// capital letter can be used by other packages.
type Config struct {
	Port     string
	Database *pgxpool.Config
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

	return Config{Port: port, Database: database}, nil
}
