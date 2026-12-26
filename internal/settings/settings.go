// Package settings reads the platform settings that can change without a release.
package settings

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// countryList matches two-letter codes in capitals with commas between: PK,GB
var countryList = regexp.MustCompile(`^[A-Z]{2}(,[A-Z]{2})*$`)

// Problem says what is wrong with a new value, or "" if it can be saved. Every
// new setting needs its check here.
func Problem(key, value string) string {
	if key == "open_markets" && !countryList.MatchString(value) {
		return "Please enter at least one country code, such as PK,GB."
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
