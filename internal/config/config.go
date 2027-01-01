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
	AppleClientIDs  []string // empty: Apple sign-in is off

	LocationFile string // empty: events are saved without a location

	ImageModelURL string // empty: no picture can be checked

	// Cloudflare R2, for photos, ID images and chat images. Without a bucket, its images are
	// off. Without one of the other three, all are off.
	R2AccountID, R2AccessKeyID, R2SecretAccessKey, R2PhotosBucket, R2IDBucket, R2ChatBucket string

	IDFingerprintKey []byte // empty: an identity can't be approved

	// The secrets of WhatsApp phone verification. If one is empty, it is off.
	WhatsAppAppSecret, WhatsAppVerifyToken string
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

	// With a short key, someone who has the database could guess the document numbers.
	fingerprintKey := os.Getenv("ID_FINGERPRINT_KEY")
	if fingerprintKey != "" && len(fingerprintKey) < 32 {
		return Config{}, errors.New("ID_FINGERPRINT_KEY is shorter than 32 characters: see .env.example")
	}

	return Config{
		Port:         port,
		Database:     database,
		JWTSecret:    []byte(jwtSecret),
		ResendAPIKey: resendAPIKey,
		EmailFrom:    emailFrom,
		APIDocs:      os.Getenv("API_DOCS") == "true",

		GoogleClientIDs: readList("GOOGLE_CLIENT_IDS"),
		AppleClientIDs:  readList("APPLE_CLIENT_IDS"),

		LocationFile: os.Getenv("LOCATION_FILE"),

		ImageModelURL: os.Getenv("IMAGE_MODEL_URL"),

		R2AccountID:       os.Getenv("R2_ACCOUNT_ID"),
		R2AccessKeyID:     os.Getenv("R2_ACCESS_KEY_ID"),
		R2SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"),
		R2PhotosBucket:    os.Getenv("R2_PHOTOS_BUCKET"),
		R2IDBucket:        os.Getenv("R2_ID_BUCKET"),
		R2ChatBucket:      os.Getenv("R2_CHAT_BUCKET"),

		IDFingerprintKey: []byte(fingerprintKey),

		WhatsAppAppSecret:   os.Getenv("WHATSAPP_APP_SECRET"),
		WhatsAppVerifyToken: os.Getenv("WHATSAPP_VERIFY_TOKEN"),
	}, nil
}

// readList reads a setting that holds values with commas between them. An empty
// value is skipped, so a stray comma can't switch a sign-in on.
func readList(name string) []string {
	var list []string
	for _, value := range strings.Split(os.Getenv(name), ",") {
		if value = strings.TrimSpace(value); value != "" {
			list = append(list, value)
		}
	}
	return list
}
