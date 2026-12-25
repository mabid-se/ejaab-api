package admin

import (
	"testing"
	"time"
)

// The key and the codes are the SHA-1 examples in RFC 6238, appendix B. They have
// 8 digits there; the last 6 are the 6-digit code.
var rfcKey = []byte("12345678901234567890")

func TestAppCodesMatchTheStandard(t *testing.T) {
	for seconds, code := range map[int64]string{
		59:          "287082",
		1111111109:  "081804",
		1111111111:  "050471",
		1234567890:  "005924",
		2000000000:  "279037",
		20000000000: "353130",
	} {
		if got := totpCode(rfcKey, seconds/30); got != code {
			t.Errorf("at %d seconds: expected %s, got %s", seconds, code, got)
		}
	}
}

func TestAnAppCodeWorksOnceAndOnlyAroundItsOwn30Seconds(t *testing.T) {
	// 005924 belongs to the 30 seconds from 1234567890 to 1234567919.
	const code, step = "005924", 41152263
	for _, c := range []struct {
		name     string
		now      int64
		lastStep int64
		want     bool
	}{
		{"on time", 1234567890, 0, true},
		{"phone 30 seconds ahead", 1234567860, 0, true},
		{"phone too far ahead", 1234567859, 0, false},
		{"last second of the next 30", 1234567949, 0, true},
		{"too old", 1234567950, 0, false},
		{"an older code was used", 1234567890, step - 1, true},
		{"already used", 1234567890, step, false},
		{"a newer code was used", 1234567890, step + 1, false},
	} {
		got, ok := findStep(rfcKey, code, time.Unix(c.now, 0), c.lastStep)
		if ok != c.want || (ok && got != step) {
			t.Errorf("%s: got step %d, %v", c.name, got, ok)
		}
	}
}
