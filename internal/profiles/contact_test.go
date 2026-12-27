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
