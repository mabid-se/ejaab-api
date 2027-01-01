package settings

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/testdb"
)

func TestOnlyPakistanIsOpenInANewDatabase(t *testing.T) {
	got, err := OpenMarkets(t.Context(), testdb.New(t))

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"PK"}; !slices.Equal(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

// setOpenMarkets does what the owner does: change the value in the database.
func setOpenMarkets(t *testing.T, pool *pgxpool.Pool, value string) {
	t.Helper()
	_, err := pool.Exec(t.Context(), "UPDATE settings SET value = $1 WHERE key = 'open_markets'", value)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAChangedValueIsUsedWithoutARestart(t *testing.T) {
	pool := testdb.New(t)
	if _, err := OpenMarkets(t.Context(), pool); err != nil {
		t.Fatal(err)
	}

	setOpenMarkets(t, pool, "PK,GB")
	got, err := OpenMarkets(t.Context(), pool)

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"PK", "GB"}; !slices.Equal(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

// expectError checks for an error that names the setting, and no countries.
func expectError(t *testing.T, got []string, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "open_markets") {
		t.Errorf("expected an error that names open_markets, got %v", err)
	}
	if got != nil {
		t.Errorf("expected no countries, got %v", got)
	}
}

func TestAMissingSettingIsAnError(t *testing.T) {
	pool := testdb.New(t)
	if _, err := pool.Exec(t.Context(), "DELETE FROM settings WHERE key = 'open_markets'"); err != nil {
		t.Fatal(err)
	}

	got, err := OpenMarkets(t.Context(), pool)

	expectError(t, got, err)
}

func TestADatabaseThatIsDownIsAnError(t *testing.T) {
	// Nothing listens on port 1.
	pool := testdb.Open(t, "postgresql://ejaab_owner:dummyPassword123@127.0.0.1:1/ejaab?sslmode=disable")

	got, err := OpenMarkets(t.Context(), pool)

	expectError(t, got, err)
}

func TestABadlyWrittenValueIsAnError(t *testing.T) {
	pool := testdb.New(t)
	for _, value := range []string{"", "Pakistan", "pk", "PK,,GB"} {
		t.Run(value, func(t *testing.T) {
			setOpenMarkets(t, pool, value)

			got, err := OpenMarkets(t.Context(), pool)

			expectError(t, got, err)
		})
	}
}

func TestABrokenLimitIsAnError(t *testing.T) {
	pool := testdb.New(t)
	for key, read := range map[string]func(context.Context, db.DBTX) (int, error){
		"max_mandatory_preferences": MaxMandatoryPreferences, "max_photos": MaxPhotos,
		"consent_reminder_days": ConsentReminderDays, "document_reminder_days": DocumentReminderDays,
		"min_match_score": MinMatchScore, "daily_recommendations": DailyRecommendations,
		"daily_invitations": DailyInvitations, "invitation_reminder_days": InvitationReminderDays,
		"invitation_second_reminder_days": InvitationSecondReminderDays, "invitation_expiry_days": InvitationExpiryDays,
	} {
		for _, change := range []string{
			"UPDATE settings SET value = '-1' WHERE key = $1",
			"DELETE FROM settings WHERE key = $1",
		} {
			if _, err := pool.Exec(t.Context(), change, key); err != nil {
				t.Fatal(err)
			}
			if got, err := read(t.Context(), pool); err == nil || !strings.Contains(err.Error(), key) {
				t.Errorf("after %s: expected an error that names %s, got %d, %v", change, key, got, err)
			}
		}
	}
}

func TestTheMinimumMatchScoreIsReadEachTime(t *testing.T) {
	pool := testdb.New(t)
	expect := func(want int) {
		t.Helper()
		if got, err := MinMatchScore(t.Context(), pool); err != nil || got != want {
			t.Errorf("expected %d, got %d, %v", want, got, err)
		}
	}
	expect(40)

	if _, err := pool.Exec(t.Context(), "UPDATE settings SET value = '60' WHERE key = 'min_match_score'"); err != nil {
		t.Fatal(err)
	}

	expect(60)
}
