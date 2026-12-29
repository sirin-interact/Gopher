package machine

import (
	"testing"
	"time"
)

func TestStamp(t *testing.T) {
	at := time.Date(2026, 3, 7, 0, 5, 9, 120_000_000, time.UTC)
	for pattern, want := range map[string]string{
		UsualStamp: "00:05:09", "dd.MM.yy h:mm a": "07.03.26 12:05 AM", "d MMM yyyy, EEEE": "7 Mar 2026, Saturday", "'at' HH 'o''clock'": "at 00 o'clock",
		"HH:mm:ss.SSS": "00:05:09.120", "": "",
	} {
		stamp, err := Stamp(pattern)
		if err != nil {
			t.Errorf("%q: %v", pattern, err)
		} else if got := stamp(at); got != want {
			t.Errorf("%q: got %q, want %q", pattern, got, want)
		}
	}
	for _, pattern := range []string{"HH 'open", "HH:mm q", "[HH]"} {
		if _, err := Stamp(pattern); err == nil {
			t.Errorf("%q is fine", pattern)
		}
	}
}
