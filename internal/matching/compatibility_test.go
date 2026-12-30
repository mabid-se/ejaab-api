package matching

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/testdb"
)

var (
	matchDay = time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	lahore   = pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	karachi  = pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	london   = pgtype.UUID{Bytes: [16]byte{3}, Valid: true}
)

func answer(text string) pgtype.Text { return pgtype.Text{String: text, Valid: true} }

func prefers(field string, values ...string) db.Preference {
	return db.Preference{Field: field, Level: "preferred", AcceptedValues: values}
}

// expectFit compares two people and checks the result, for someone who answered.
func expectFit(t *testing.T, viewer, other matchable, preference db.Preference, want fit) {
	t.Helper()
	if got := compare(viewer, other, preference, matchDay); got != (comparison{fit: want}) {
		t.Errorf("%s: got %+v, want fit %d", preference.Field, got, want)
	}
}

// The tables of MATCHMAKING_REQUIREMENTS §8, copied by hand. Each row starts with the
// viewer's answer, and the first row has the answers of the other person.
func TestEveryCellOfTheCompatibilityTables(t *testing.T) {
	tables := []struct {
		field         string
		viewer, other func(c *db.Candidate, text string)
		table         string
	}{
		{
			"livingArrangement",
			func(c *db.Candidate, text string) { c.LivingArrangement = answer(text) },
			func(c *db.Candidate, text string) { c.LivingArrangement = answer(text) },
			`-                    separate_home with_my_family with_partners_family flexible
			 separate_home        C             X              W                    C
			 with_my_family       X             X              C                    C
			 with_partners_family W             C              X                    C
			 flexible             C             C              C                    C`,
		},
		{ // in the same country, but not in the same city
			"relocation",
			func(c *db.Candidate, text string) {
				c.Relocation, c.Country, c.CityID = answer(text), answer("PK"), lahore
			},
			func(c *db.Candidate, text string) {
				c.Relocation, c.Country, c.CityID = answer(text), answer("PK"), karachi
			},
			`-                     willing partner_must_relocate either open_to_discussing
			 willing               C       C                     C      C
			 partner_must_relocate C       X                     C      W
			 either                C       C                     C      C
			 open_to_discussing    C       W                     C      W`,
		},
		{
			"futureChildren",
			func(c *db.Candidate, text string) { c.FutureChildren = answer(text) },
			func(c *db.Candidate, text string) { c.FutureChildren = answer(text) },
			`-         want dont_want open
			 want      C    X         C
			 dont_want X    C         C
			 open      C    C         C`,
		},
		{ // the columns say whether the other person has children
			"existingChildren",
			func(c *db.Candidate, text string) { c.AcceptPartnerWithChildren = answer(text) },
			func(c *db.Candidate, text string) { c.HasChildren = pgtype.Bool{Bool: text == "true", Valid: true} },
			`-    true false
			 yes  C    C
			 no   X    C
			 open C    C`,
		},
		{ // the columns are the other person's own plan
			"partnerCareer",
			func(c *db.Candidate, text string) { c.PartnerCareer = answer(text) },
			func(c *db.Candidate, text string) { c.CareerPlan = answer(text) },
			`-                  continue_working flexible plan_to_stop not_working
			 continue           C                C        X            W
			 flexible           C                C        C            C
			 no_preference      C                C        C            C
			 prefer_not_working X                C        C            C`,
		},
		{
			"familyRole",
			func(c *db.Candidate, text string) { c.FamilyRole = answer(text) },
			func(c *db.Candidate, text string) { c.FamilyRole = answer(text) },
			`-              independent family_input joint_decision family_leads
			 independent    C           W            X              X
			 family_input   W           C            W              X
			 joint_decision X           W            C              W
			 family_leads   X           X            W              C`,
		},
		{
			"marriageTimeline",
			func(c *db.Candidate, text string) { c.MarriageTimeline = answer(text) },
			func(c *db.Candidate, text string) { c.MarriageTimeline = answer(text) },
			`-              within_6_months 6_to_12_months 1_to_2_years not_sure
			 within_6_months C               W              X            W
			 6_to_12_months  W               C              W            W
			 1_to_2_years    X               W              C            W
			 not_sure        W               W              W            W`,
		},
	}
	fits := map[string]fit{"C": compatible, "W": worthDiscussing, "X": conflict}
	for _, tt := range tables {
		rows := strings.Split(tt.table, "\n")
		columns := strings.Fields(rows[0])
		for _, row := range rows[1:] {
			cells := strings.Fields(row)
			for i := 1; i < len(columns); i++ {
				t.Run(tt.field+" "+cells[0]+" with "+columns[i], func(t *testing.T) {
					var viewer, other matchable
					tt.viewer(&viewer.Candidate, cells[0])
					tt.other(&other.Candidate, columns[i])
					expectFit(t, viewer, other, prefers(tt.field), fits[cells[i]])
				})
			}
		}
	}
}

func TestAMandatoryLivingArrangementOfEitherIsStricter(t *testing.T) {
	tests := []struct {
		hafsasLevel, alisLevel string
		want                   fit
	}{
		{"preferred", "preferred", worthDiscussing},
		{"mandatory", "preferred", conflict},
		{"preferred", "mandatory", conflict},
	}
	for _, tt := range tests {
		t.Run("hafsa "+tt.hafsasLevel+", ali "+tt.alisLevel, func(t *testing.T) {
			hers := db.Preference{Field: "livingArrangement", Level: tt.hafsasLevel}
			his := db.Preference{Field: "livingArrangement", Level: tt.alisLevel}
			// Another Mandatory preference makes no difference.
			smoking := db.Preference{Field: "smoking", Level: "mandatory", AcceptedValues: []string{"never"}}
			hafsa := matchable{Candidate: db.Candidate{LivingArrangement: answer("separate_home")}, preferences: []db.Preference{smoking, hers}}
			ali := matchable{Candidate: db.Candidate{LivingArrangement: answer("with_partners_family")}, preferences: []db.Preference{smoking, his}}
			expectFit(t, hafsa, ali, hers, tt.want)
			expectFit(t, ali, hafsa, his, tt.want)
		})
	}
}

func TestRelocationLooksAtWhereTheTwoLive(t *testing.T) {
	type home struct {
		country string
		city    pgtype.UUID
	}
	lives := func(at home, relocation string, countries ...string) matchable {
		return matchable{Candidate: db.Candidate{
			Country: answer(at.country), CityID: at.city, Relocation: answer(relocation), RelocationCountries: countries,
		}}
	}
	inLahore, inKarachi, inLondon := home{"PK", lahore}, home{"PK", karachi}, home{"GB", london}
	tests := []struct {
		name       string
		hafsa, ali matchable
		want       fit
	}{
		{"same city", lives(inLahore, "partner_must_relocate"), lives(inLahore, "partner_must_relocate"), compatible},
		{"same city, other countries listed", lives(inLahore, "willing", "AE"), lives(inLahore, "willing", "AE"), compatible},
		{"same country, other countries listed", lives(inLahore, "willing", "AE"), lives(inKarachi, "willing", "AE"), compatible},
		{"no countries listed", lives(inLahore, "willing"), lives(inLondon, "partner_must_relocate"), compatible},
		{"her list has his country", lives(inLahore, "willing", "AE", "GB"), lives(inLondon, "partner_must_relocate"), compatible},
		{"both lists have the other's country", lives(inLahore, "either", "GB"), lives(inLondon, "either", "PK"), compatible},
		{"her list misses his country", lives(inLahore, "willing", "AE"), lives(inLondon, "partner_must_relocate"), conflict},
		{"only his list misses hers", lives(inLahore, "willing", "GB"), lives(inLondon, "partner_must_relocate", "AE"), conflict},
		{"different countries, both want the other to move", lives(inLahore, "partner_must_relocate"), lives(inLondon, "partner_must_relocate"), conflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectFit(t, tt.hafsa, tt.ali, prefers("relocation"), tt.want)
			expectFit(t, tt.ali, tt.hafsa, prefers("relocation"), tt.want)
		})
	}

	// In the same city the question doesn't matter, so no answer is fine too.
	silent := matchable{Candidate: db.Candidate{Country: answer("PK"), CityID: lahore}}
	got := compare(lives(inLahore, "willing"), silent, prefers("relocation"), matchDay)
	if want := (comparison{fit: compatible, notAnswered: true}); got != want {
		t.Errorf("same city without an answer: got %+v, want %+v", got, want)
	}
}

func number(n int32) pgtype.Int4 { return pgtype.Int4{Int32: n, Valid: true} }

func between(field string, low, high pgtype.Int4) db.Preference {
	return db.Preference{Field: field, Level: "preferred", Minimum: low, Maximum: high}
}

func bornOn(year int, month time.Month, day int) pgtype.Date {
	return pgtype.Date{Time: time.Date(year, month, day, 0, 0, 0, 0, time.UTC), Valid: true}
}

func TestAnAnswerMustBeAmongTheAcceptedOnes(t *testing.T) {
	none := pgtype.Int4{}
	punjab, lahoreCity, sindh := "punjab-id", "lahore-id", "sindh-id"
	hafsa := matchable{
		Candidate: db.Candidate{
			Sect: answer("sunni"), Practice: answer("prefer_not_to_say"), Smoking: answer("never"),
			Revert:        pgtype.Bool{Bool: false, Valid: true},
			Nationalities: []string{"PK", "GB"}, HeightCm: number(163),
			DateOfBirth: bornOn(1998, 6, 15), // 28 today, on matchDay
		},
		options: map[string][]string{
			"city":     {lahoreCity, punjab},
			"language": {"urdu-id", "asian-languages-id", "english-id", "european-languages-id"},
		},
	}
	tests := []struct {
		name       string
		preference db.Preference
		want       fit
	}{
		{"one of several values", prefers("sect", "just_muslim", "sunni"), compatible},
		{"another value", prefers("sect", "shia"), conflict},
		{"no is an answer", prefers("revert", "false"), compatible},
		{"no is not yes", prefers("revert", "true"), conflict},
		{"prefer not to say", prefers("practice", "very_practising", "practising", "moderately_practising", "not_practising"), conflict},

		{"one of two nationalities", prefers("nationality", "GB", "US"), compatible},
		{"none of the nationalities", prefers("nationality", "US"), conflict},
		{"one of two languages", prefers("language", "english-id"), compatible},
		{"none of the languages", prefers("language", "arabic-id"), conflict},
		{"a first-level option", prefers("city", punjab), compatible},
		{"the option itself", prefers("city", lahoreCity), compatible},
		{"another first-level option", prefers("city", sindh), conflict},

		{"inside a range", between("heightCm", number(160), number(170)), compatible},
		{"on the lowest", between("heightCm", number(163), number(170)), compatible},
		{"on the highest", between("heightCm", number(150), number(163)), compatible},
		{"below a range", between("heightCm", number(164), number(170)), conflict},
		{"above a range", between("heightCm", number(150), number(162)), conflict},
		{"only a lowest", between("heightCm", number(160), none), compatible},
		{"below the only lowest", between("heightCm", number(164), none), conflict},
		{"only a highest", between("heightCm", none, number(170)), compatible},
		{"above the only highest", between("heightCm", none, number(162)), conflict},

		{"the new age counts on the birthday", between("age", number(28), number(30)), compatible},
		{"the old age no longer counts", between("age", number(25), number(27)), conflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { expectFit(t, matchable{}, hafsa, tt.preference, tt.want) })
	}

	// One day before her birthday she is still 27.
	got := compare(matchable{}, hafsa, between("age", number(25), number(27)), matchDay.AddDate(0, 0, -1))
	if got.fit != compatible {
		t.Errorf("the day before the birthday: got %+v", got)
	}
}

// allPreferenceFields asks the database for every field that a preference can be about.
func allPreferenceFields(t *testing.T) []string {
	t.Helper()
	rows, err := testdb.New(t).Query(t.Context(), `
		SELECT (regexp_matches(pg_get_constraintdef(oid), '\x27([A-Za-z]+)\x27', 'g'))[1]
		FROM pg_constraint WHERE conrelid = 'preferences'::regclass AND conname = 'preferences_field_check'`)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(fields) < 27 {
		t.Fatalf("got fields %v, error %v", fields, err)
	}
	return fields
}

// The database knows every field that a preference can be about, so a new field without a
// rule fails here.
func TestEveryPreferenceFieldHasARuleAndNoticesAMissingAnswer(t *testing.T) {
	yes := pgtype.Bool{Bool: true, Valid: true}
	// Someone who answered everything, and likes someone just like that.
	full := matchable{
		Candidate: db.Candidate{
			MaritalStatus: answer("widowed"), Sect: answer("shia"), Movement: answer("bohra"), Madhhab: answer("jafari"),
			Practice: answer("practising"), Prayer: answer("usually"), Hijab: answer("niqab"), Beard: yes,
			HalalDiet: answer("mostly"), Revert: yes, Smoking: answer("trying_to_quit"),
			Nationalities: []string{"TR"}, Country: answer("PK"), CityID: lahore, HeightCm: number(170),
			DateOfBirth: bornOn(1996, 1, 1), LivingArrangement: answer("flexible"), Relocation: answer("either"),
			FutureChildren: answer("open"), AcceptPartnerWithChildren: answer("yes"), HasChildren: yes,
			PartnerCareer: answer("flexible"), CareerPlan: answer("flexible"), FamilyRole: answer("family_input"),
			MarriageTimeline: answer("1_to_2_years"),
		},
		options: map[string][]string{
			"city": {"a"}, "educationLevel": {"b"}, "fieldOfStudy": {"c"}, "profession": {"d"}, "language": {"e"},
		},
	}
	liked := map[string]db.Preference{
		"age": between("age", number(30), number(30)), "heightCm": between("heightCm", number(170), number(170)),
	}
	for field, value := range map[string]string{
		"maritalStatus": "widowed", "sect": "shia", "movement": "bohra", "madhhab": "jafari", "practice": "practising",
		"prayer": "usually", "hijab": "niqab", "beard": "true", "halalDiet": "mostly", "revert": "true",
		"smoking": "trying_to_quit", "nationality": "TR", "country": "PK",
		"city": "a", "educationLevel": "b", "fieldOfStudy": "c", "profession": "d", "language": "e",
	} {
		liked[field] = prefers(field, value)
	}
	for _, field := range []string{
		"livingArrangement", "relocation", "futureChildren", "partnerCareer", "existingChildren", "familyRole", "marriageTimeline",
	} {
		liked[field] = prefers(field)
	}

	for _, field := range allPreferenceFields(t) {
		t.Run(field, func(t *testing.T) {
			preference, known := liked[field]
			if !known {
				t.Fatal("add this field to the test")
			}
			expectFit(t, full, full, preference, compatible)
			if field == "age" { // everyone has a date of birth
				return
			}
			got := compare(full, matchable{}, preference, matchDay)
			if want := (comparison{fit: conflict, notAnswered: true}); got != want {
				t.Errorf("without an answer: got %+v, want %+v", got, want)
			}
		})
	}
}
