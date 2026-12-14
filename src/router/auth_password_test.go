package router

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientIP(t *testing.T) {
	cases := []struct{ remote, realIP, want string }{
		{"172.20.0.2:5555", "81.1.2.3", "81.1.2.3"},          // via docker proxy
		{"172.20.0.2:5555", "", "172.20.0.2"},                // proxy without header
		{"66.132.172.100:4444", "1.2.3.4", "66.132.172.100"}, // public peer can't spoof
		{"127.0.0.1:4444", "81.1.2.3", "81.1.2.3"},
		{"172.20.0.2:5555", "garbage", "172.20.0.2"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = c.remote
		if c.realIP != "" {
			r.Header.Set("X-Real-IP", c.realIP)
		}
		if got := clientIP(r); got != c.want {
			t.Errorf("remote %s real %q: got %s, want %s", c.remote, c.realIP, got, c.want)
		}
	}
}

func TestLoginLockoutIsPerIP(t *testing.T) {
	loginFailures = map[string][]time.Time{}
	for i := 0; i < maxLoginFailures; i++ {
		loginFailed("6.6.6.6")
	}
	if !loginLocked("6.6.6.6") {
		t.Error("attacker IP should be locked")
	}
	if loginLocked("81.1.2.3") {
		t.Error("real member on another IP must not be locked")
	}
}

func TestParseMemberUsername(t *testing.T) {
	for in, want := range map[string]bool{"#1234": true, " #7 ": true, "1234": false, "#": false, "#0": false, "#-3": false, "P12": false, "#12a": false} {
		if _, err := parseMemberUsername(in); (err == nil) != want {
			t.Errorf("%q: got err %v, want ok=%v", in, err, want)
		}
	}
}
