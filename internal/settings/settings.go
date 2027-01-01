// Package settings reads the platform settings that can change without a release.
package settings

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// countryList matches two-letter codes in capitals with commas between: PK,GB
var countryList = regexp.MustCompile(`^[A-Z]{2}(,[A-Z]{2})*$`)

// oneToTwenty matches a whole number from 1 to 20.
var oneToTwenty = regexp.MustCompile(`^([1-9]|1[0-9]|20)$`)

// oneToNinety matches a whole number from 1 to 90.
var oneToNinety = regexp.MustCompile(`^([1-9]|[1-8][0-9]|90)$`)

// oneToHundred matches a whole number from 1 to 100.
var oneToHundred = regexp.MustCompile(`^([1-9][0-9]?|100)$`)

// oneToYear matches a whole number from 1 to 365.
var oneToYear = regexp.MustCompile(`^([1-9][0-9]?|[12][0-9]{2}|3[0-5][0-9]|36[0-5])$`)

// zeroToHundred matches a whole number from 0 to 100.
var zeroToHundred = regexp.MustCompile(`^(0|[1-9][0-9]?|100)$`)

// Problem says what is wrong with a new value, or "" if it can be saved. Every
// new setting needs its check here.
func Problem(key, value string) string {
	if key == "open_markets" && !countryList.MatchString(value) {
		return "Please enter at least one country code, such as PK,GB."
	}
	if (key == "max_mandatory_preferences" || key == "max_photos" || key == "daily_recommendations") && !oneToTwenty.MatchString(value) {
		return "Please enter a whole number from 1 to 20."
	}
	if (key == "consent_reminder_days" || key == "document_reminder_days" || key == "invitation_reminder_days" ||
		key == "invitation_second_reminder_days") && !oneToNinety.MatchString(value) {
		return "Please enter a whole number from 1 to 90."
	}
	if key == "daily_invitations" && !oneToHundred.MatchString(value) {
		return "Please enter a whole number from 1 to 100."
	}
	if key == "invitation_expiry_days" && !oneToYear.MatchString(value) {
		return "Please enter a whole number from 1 to 365."
	}
	if key == "min_match_score" && !zeroToHundred.MatchString(value) {
		return "Please enter a whole number from 0 to 100."
	}
	return ""
}

// OpenMarkets returns the countries where people can register, e.g. ["PK"].
// If the setting can't be read it returns an error and no countries, so nobody
// can register by mistake.
//
// Go idea: db.DBTX is an interface, a list of methods. Anything that has those
// methods fits, so the caller can pass the pool or a transaction.
func OpenMarkets(ctx context.Context, database db.DBTX) ([]string, error) {
	// GetSetting is written by sqlc from settings.sql.
	value, err := db.New(database).GetSetting(ctx, "open_markets")
	if err != nil {
		// Go idea: %w puts the original error inside the new one, so its cause
		// is kept.
		return nil, fmt.Errorf("read setting open_markets: %w", err)
	}
	if !countryList.MatchString(value) {
		return nil, fmt.Errorf("setting open_markets is badly written: %q", value)
	}
	return strings.Split(value, ","), nil
}

// MaxMandatoryPreferences returns how many partner preferences a candidate can
// have as Mandatory (DEC-185).
func MaxMandatoryPreferences(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "max_mandatory_preferences", oneToTwenty)
}

// MaxPhotos returns how many photos a candidate can have.
func MaxPhotos(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "max_photos", oneToTwenty)
}

// ConsentReminderDays returns after how many days a representative is reminded that the
// candidate has not finished the consent step (DEC-048).
func ConsentReminderDays(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "consent_reminder_days", oneToNinety)
}

// DocumentReminderDays returns how many days before their ID document expires a person is
// reminded (DEC-196).
func DocumentReminderDays(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "document_reminder_days", oneToNinety)
}

// MinMatchScore returns the lowest match score that may be recommended, as a percentage
// (DEC-121).
func MinMatchScore(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "min_match_score", zeroToHundred)
}

// DailyRecommendations returns how many people a candidate is recommended each day, at most
// (DEC-100).
func DailyRecommendations(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "daily_recommendations", oneToTwenty)
}

// DailyInvitations returns how many invitations a candidate and their representatives can
// send together each day (DEC-055).
func DailyInvitations(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "daily_invitations", oneToHundred)
}

// InvitationReminderDays returns after how many days without an answer the recipient of an
// invitation is reminded (DEC-066).
func InvitationReminderDays(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "invitation_reminder_days", oneToNinety)
}

// InvitationSecondReminderDays returns after how many days, counted from when the invitation
// was sent, they are reminded for the last time (DEC-066).
func InvitationSecondReminderDays(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "invitation_second_reminder_days", oneToNinety)
}

// InvitationExpiryDays returns after how many days without an answer an invitation expires
// (DEC-056).
func InvitationExpiryDays(ctx context.Context, database db.DBTX) (int, error) {
	return readNumber(ctx, database, "invitation_expiry_days", oneToYear)
}

// readNumber reads a setting that holds a whole number. allowed says which ones.
func readNumber(ctx context.Context, database db.DBTX, key string, allowed *regexp.Regexp) (int, error) {
	value, err := db.New(database).GetSetting(ctx, key)
	if err != nil {
		return 0, fmt.Errorf("read setting %s: %w", key, err)
	}
	if !allowed.MatchString(value) {
		return 0, fmt.Errorf("setting %s is badly written: %q", key, value)
	}
	return strconv.Atoi(value)
}
