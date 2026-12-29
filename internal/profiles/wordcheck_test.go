package profiles

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// found writes flags as one text, such as "complexion: fair girl, caste: Rajput".
func found(flags []Flag) string {
	var all []string
	for _, flag := range flags {
		all = append(all, flag.Rule+": "+flag.Text)
	}
	return strings.Join(all, ", ")
}

func TestDemandsAboutCasteAndComplexionAreFlagged(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ field, text, want string }{
		{"lookingFor", "Looking for a fair girl, Rajput family only", "complexion: fair girl, caste: Rajput"},
		{"aboutMe", "Looking for a fair girl, Rajput family only", "complexion: fair girl, caste: Rajput"},

		// Complexion, in every text.
		{"aboutMe", "My COMPLEXION is good", "complexion: COMPLEXION"},
		{"aboutMyFamily", "They like white  skin", "complexion: white  skin"},
		{"jobTitle", "Model, saaf rang", "complexion: saaf rang"},
		{"aboutMe", "gori rangat, not sanwli", "complexion: gori rangat, complexion: sanwli"},
		{"aboutMe", "Fair\nskin colour matters", "complexion: skin colour"}, // two sentences
		{"lookingFor", "ایک گوری لڑکی", "complexion: گوری"},
		{"lookingFor", "اچھی رنگت۔", "complexion: رنگت"},

		// Caste, always in "What I'm looking for".
		{"lookingFor", "A Syed family", "caste: Syed"},
		{"lookingFor", "Caste is not important. Jatt or Arain", "caste: Caste, caste: Jatt, caste: Arain"},
		{"lookingFor", "اپنی برادری", "caste: برادری"},

		// Caste in the other texts, only as a demand in the same sentence.
		{"aboutMyFamily", "We marry within our biradari", "caste: biradari"},
		{"aboutMe", "صرف اپنی ذات", "caste: ذات"},
		{"aboutMyFamily", "Sirf Syed-families", "caste: Syed"},
	} {
		if got := found(flagText(test.field, test.text)); got != test.want {
			t.Errorf("%s %q: expected %q, got %q", test.field, test.text, test.want, got)
		}
	}
}

func TestOrdinaryTextsAreNotFlagged(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ field, text string }{
		{"aboutMyFamily", "We are a Syed family from Multan"},
		{"aboutMyFamily", "We are Rajput. I am the only son"}, // two sentences
		{"aboutMyFamily", "ہم سید ذات سے ہیں۔ میں صرف ایک بیٹا ہوں"},
		{"aboutMe", "I am a fair and honest person"},
		{"lookingFor", "Someone fair. Man or woman, everyone deserves respect"},
		{"lookingFor", "A fairly tall girl who likes buttons and jatropha"}, // only whole words count
		{"lookingFor", "Someone like Khan or Malik"},
		{"jobTitle", "Manager, Sheikh Zayed Hospital"},
		{"aboutMe", ""},
	} {
		if got := flagText(test.field, test.text); len(got) != 0 {
			t.Errorf("%s %q: expected no flags, got %q", test.field, test.text, found(got))
		}
	}
}

func TestEveryTextOfAProfileIsChecked(t *testing.T) {
	t.Parallel()
	text := func(value string) pgtype.Text { return pgtype.Text{String: value, Valid: true} }
	flags := FlagTexts(db.Candidate{
		AboutMe: text("wheatish"), AboutMyFamily: text("dusky"), LookingFor: text("Memon"), JobTitle: text("gora"),
	})
	var fields []string
	for _, flag := range flags {
		fields = append(fields, flag.Field+" "+flag.Text)
	}
	if got := strings.Join(fields, ", "); got != "aboutMe wheatish, aboutMyFamily dusky, lookingFor Memon, jobTitle gora" {
		t.Errorf("wrong flags: %s", got)
	}
	if FlagTexts(db.Candidate{}) == nil {
		t.Error("expected an empty list, not nil, so the dashboard never receives null")
	}
}
