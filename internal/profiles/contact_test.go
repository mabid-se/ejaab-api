package profiles

import "testing"

func TestContactDetailsAreFound(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"0300 1234567", "+92-300-123.4567", "(0300) 123 45 67", "۰۳۰۰۱۲۳۴۵۶۷", "٠٣٠٠١٢٣٤٥٦٧", "1234567", "0300–1234567",
		"20152019",                // eight digits together are not two years
		"2015-2019, 0300 1234567", // years don't hide a number
		"ali@example.com", "@ali_khan", "write to @ali",
		"www.example.net", "https://example.net", "HTTP://EXAMPLE.NET",
		"example.pk/ali", "Example.COM", "see example.com.", "t.me/ali",
	} {
		if !hasContactDetails(text) {
			t.Errorf("expected contact details in %q", text)
		}
	}
}

func TestOrdinaryTextHasNoContactDetails(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"", "born in 1995", "2015-2019", "2015 – 2019", "5 brothers, 2 sisters", "We are a Syed family from Multan", "MSc.Physics",
		"123456",                         // too short for a phone number
		"BSc 2012-2016. 2 years of work", // the years don't count as part of a number
		"ASP.NET developer", "Node.js developer", "Engineer @ a bank", "He is kind.Me too",
	} {
		if hasContactDetails(text) {
			t.Errorf("expected no contact details in %q", text)
		}
	}
}

// M6-05, AC-1
func TestLinksAreFound(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"bit.ly/abc", "www.example.com", "WWW.Example.net", "https://example.net", "see example.com.", "example.pk/ali",
		"یہ دیکھیں www.example.net", "ye dekho t.me/ali", "یہ example.com ہے",
		"ali@example.com or example.com", // an email address doesn't hide a link
		"https://ali@example.net", "example.com/@ali",
	} {
		if !HasLink(text) {
			t.Errorf("expected a link in %q", text)
		}
	}
}

// M6-05, AC-2 and AC-3
func TestOtherContactDetailsAndOrdinaryTextAreNotLinks(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"0300 1234567", "۰۳۰۰۱۲۳۴۵۶۷", "ali@example.com", "Ali.Khan@example.pk, or call me", "@ali_khan", "I am @ali.pk there",
		"", "3.5 years", "ok.thanks", "Awww... mashallah", "awww.so nice", "۳.۵ سال", "ٹھیک ہے۔شکریہ", "ٹھیک.شکریہ", "theek hai.shukriya",
		"M.Phil/PhD", "ASP.NET developer", "Is 5:30 ok?",
	} {
		if HasLink(text) {
			t.Errorf("expected no link in %q", text)
		}
	}
}
