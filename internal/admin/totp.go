package admin

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"time"
)

// totpCode returns the code that an authenticator app shows. The app and the
// server share a key, and both mix it with the number of the current 30-second
// period ("step"), so they get the same code. This is the public standard
// RFC 6238, and authenticator apps expect SHA-1. It is safe for this use.
func totpCode(key []byte, step int64) string {
	mac := hmac.New(sha1.New, key)
	binary.Write(mac, binary.BigEndian, step) // writing to a hash never fails
	sum := mac.Sum(nil)

	// The standard uses the last 4 bits to choose which 4 bytes become the code.
	start := sum[len(sum)-1] & 0x0f
	number := binary.BigEndian.Uint32(sum[start:]) & 0x7fffffff
	return fmt.Sprintf("%06d", number%1_000_000)
}

// findStep checks a code and returns the step it belongs to. Phone clocks differ,
// so the steps just before and after now also count. A step up to lastStep is
// refused, so each code works only once.
func findStep(key []byte, code string, now time.Time, lastStep int64) (int64, bool) {
	current := now.Unix() / 30
	for step := current - 1; step <= current+1; step++ {
		// hmac.Equal always takes the same time, so timing gives no hints.
		if step > lastStep && hmac.Equal([]byte(totpCode(key, step)), []byte(code)) {
			return step, true
		}
	}
	return 0, false
}
