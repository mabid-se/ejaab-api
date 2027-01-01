package config

import (
	"slices"
	"strings"
	"testing"
)

func TestServerDoesNotStartWithoutAUsableDatabaseURL(t *testing.T) {
	// Go idea: a "table test" runs the same check on a list of cases.
	cases := map[string]string{
		"missing":        "",
		"bad port":       "postgresql://ejaab_owner:dummyPassword123@localhost:notaport/ejaab",
		"not an address": "dummyPassword123 is not an address",
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", value) // put back when the test ends

			_, err := Load()

			if err == nil {
				t.Fatal("expected an error, got none")
			}
			if !strings.Contains(err.Error(), "DATABASE_URL") {
				t.Errorf("the message should name DATABASE_URL, got %q", err)
			}
			for _, secret := range []string{"dummyPassword123", "ejaab_owner", "notaport"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("the message shows part of the value: %q", err)
				}
			}
		})
	}
}

// setGoodSettings gives every required setting a usable, made-up value.
func setGoodSettings(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgresql://ejaab_owner:dummyPassword123@localhost:5432/ejaab")
	t.Setenv("JWT_SECRET", "fake-secret-that-is-32-characters")
	t.Setenv("RESEND_API_KEY", "fake-key")
	t.Setenv("EMAIL_FROM", "login@example.com")
}

func TestServerDoesNotStartWithoutTheLoginSettings(t *testing.T) {
	cases := []struct{ name, setting, value string }{
		{"no secret", "JWT_SECRET", ""},
		{"secret too short", "JWT_SECRET", "only-31-characters-long-secret!"},
		{"no email key", "RESEND_API_KEY", ""},
		{"no sender", "EMAIL_FROM", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			setGoodSettings(t)
			t.Setenv(c.setting, c.value)

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), c.setting) {
				t.Fatalf("expected an error that names %s, got %v", c.setting, err)
			}
			if c.value != "" && strings.Contains(err.Error(), c.value) {
				t.Errorf("the message shows the value: %q", err)
			}
		})
	}
}

func TestGoodSettingsAreAccepted(t *testing.T) {
	setGoodSettings(t)
	t.Setenv("PORT", "")

	cfg, err := Load()

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.Database.ConnConfig.Database != "ejaab" {
		t.Errorf("expected database ejaab, got %q", cfg.Database.ConnConfig.Database)
	}
	if cfg.Port != "8080" {
		t.Errorf("expected the default port 8080, got %q", cfg.Port)
	}
	if string(cfg.JWTSecret) != "fake-secret-that-is-32-characters" || cfg.ResendAPIKey != "fake-key" || cfg.EmailFrom != "login@example.com" {
		t.Error("the login settings were not read")
	}
}

func TestOnlyTrueSwitchesTheSwaggerPageOn(t *testing.T) {
	for value, want := range map[string]bool{"true": true, "": false, "false": false, "1": false, "yes": false} {
		setGoodSettings(t)
		t.Setenv("API_DOCS", value)

		cfg, err := Load()

		if err != nil || cfg.APIDocs != want {
			t.Errorf("API_DOCS=%q: expected %v, got %v %v", value, want, cfg.APIDocs, err)
		}
	}
}

func TestGoogleIDsAreReadFromAListWithCommas(t *testing.T) {
	for value, want := range map[string][]string{
		"":                       nil,
		" , ":                    nil,
		"ejaab-web":              {"ejaab-web"},
		"ejaab-web, ejaab-ios ,": {"ejaab-web", "ejaab-ios"},
	} {
		setGoodSettings(t)
		t.Setenv("GOOGLE_CLIENT_IDS", value)

		cfg, err := Load()

		if err != nil || !slices.Equal(cfg.GoogleClientIDs, want) {
			t.Errorf("%q: expected %q, got %q %v", value, want, cfg.GoogleClientIDs, err)
		}
	}
}

func TestAppleIDsAreSeparateFromGoogleIDs(t *testing.T) {
	setGoodSettings(t)
	t.Setenv("GOOGLE_CLIENT_IDS", "ejaab-web")
	t.Setenv("APPLE_CLIENT_IDS", "app.ejaab, app.ejaab.web")

	cfg, err := Load()

	if err != nil || !slices.Equal(cfg.AppleClientIDs, []string{"app.ejaab", "app.ejaab.web"}) || !slices.Equal(cfg.GoogleClientIDs, []string{"ejaab-web"}) {
		t.Errorf("got %q and %q %v", cfg.AppleClientIDs, cfg.GoogleClientIDs, err)
	}
}

func TestTheFileStorageIsOptional(t *testing.T) {
	names := []string{"R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY", "R2_PHOTOS_BUCKET", "R2_ID_BUCKET", "R2_CHAT_BUCKET"}
	for _, want := range [][]string{{"", "", "", "", "", ""}, {"fake-account", "fake-key", "fake-secret", "fake-photos", "fake-ids", "fake-chat"}} {
		setGoodSettings(t)
		for i, name := range names {
			t.Setenv(name, want[i])
		}

		cfg, err := Load()

		if got := []string{cfg.R2AccountID, cfg.R2AccessKeyID, cfg.R2SecretAccessKey, cfg.R2PhotosBucket, cfg.R2IDBucket, cfg.R2ChatBucket}; err != nil || !slices.Equal(got, want) {
			t.Errorf("expected %q, got %q %v", want, got, err)
		}
	}
}

func TestTheWhatsAppSecretsAreOptional(t *testing.T) {
	for _, want := range [][]string{{"", ""}, {"fake-app-secret", "fake-verify-token"}} {
		setGoodSettings(t)
		t.Setenv("WHATSAPP_APP_SECRET", want[0])
		t.Setenv("WHATSAPP_VERIFY_TOKEN", want[1])

		cfg, err := Load()

		if got := []string{cfg.WhatsAppAppSecret, cfg.WhatsAppVerifyToken}; err != nil || !slices.Equal(got, want) {
			t.Errorf("expected %q, got %q %v", want, got, err)
		}
	}
}

func TestTheLocationFileIsOptional(t *testing.T) {
	for _, want := range []string{"", "C:/ejaab-data/dbip-city-lite.mmdb"} {
		setGoodSettings(t)
		t.Setenv("LOCATION_FILE", want)

		cfg, err := Load()

		if err != nil || cfg.LocationFile != want {
			t.Errorf("expected %q, got %q %v", want, cfg.LocationFile, err)
		}
	}
}

func TestTheFingerprintKeyIsOptionalButNeverShort(t *testing.T) {
	for value, good := range map[string]bool{"": true, "fake-key-that-is-32-characters-ok": true, "only-31-characters-long-secret!": false} {
		setGoodSettings(t)
		t.Setenv("ID_FINGERPRINT_KEY", value)

		cfg, err := Load()

		if good && (err != nil || string(cfg.IDFingerprintKey) != value) {
			t.Errorf("%q must be accepted, got %q %v", value, cfg.IDFingerprintKey, err)
		}
		if !good && (err == nil || !strings.Contains(err.Error(), "ID_FINGERPRINT_KEY") || strings.Contains(err.Error(), value)) {
			t.Errorf("expected an error that names only the setting, got %v", err)
		}
	}
}

func TestTheImageModelIsOptional(t *testing.T) {
	for _, want := range []string{"", "http://localhost:8000"} {
		setGoodSettings(t)
		t.Setenv("IMAGE_MODEL_URL", want)

		cfg, err := Load()

		if err != nil || cfg.ImageModelURL != want {
			t.Errorf("expected %q, got %q %v", want, cfg.ImageModelURL, err)
		}
	}
}
