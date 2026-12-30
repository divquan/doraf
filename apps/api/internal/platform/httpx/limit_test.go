package httpx

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"testing/synctest"
	"time"
)

var discard = slog.New(slog.DiscardHandler)

func TestLimiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limiter, limit := NewLimiter(), Limit{Count: 2, Every: time.Minute}
		allow := func(who string) error { return limiter.Allow("rule", who, limit) }
		if allow("a") != nil || allow("a") != nil {
			t.Error("refused within the limit")
		}
		time.Sleep(20 * time.Second)
		err, _ := allow("a").(*Error)
		if err == nil || err.Status != http.StatusTooManyRequests || err.RetryAfter != 40*time.Second {
			t.Errorf("beyond the limit: %+v", err)
		}
		if allow("b") != nil || limiter.Allow("other", "a", limit) != nil {
			t.Error("callers or rules share a count")
		}
		time.Sleep(40 * time.Second)
		if allow("a") != nil {
			t.Error("refused in the next period")
		}
		time.Sleep(2 * time.Minute)
		if _ = allow("c"); len(limiter.windows) != 1 {
			t.Errorf("%d windows are kept after all but one ended", len(limiter.windows))
		}
		for caller := range maxWindows + 100 {
			_ = allow(strconv.Itoa(caller))
		}
		if len(limiter.windows) > maxWindows {
			t.Errorf("%d windows are kept", len(limiter.windows))
		}
	})
}

func TestCallerAddress(t *testing.T) {
	const secret = "a shared secret"
	cases := []struct{ peer, claimed, secret, want string }{
		{"192.0.2.1:99", "", "", "192.0.2.1"},
		{"192.0.2.1:99", "198.51.100.7", "", "192.0.2.1"},
		{"192.0.2.1:99", "198.51.100.7", "wrong", "192.0.2.1"},
		{"192.0.2.1:99", "198.51.100.7", secret, "198.51.100.7"},
		{"192.0.2.1:99", "not an address", secret, "192.0.2.1"},
		{"[2001:db8:1:2:3::9]:99", "", "", "2001:db8:1:2::/64"},
		{"[::ffff:192.0.2.1]:99", "", "", "192.0.2.1"},
	}
	for _, test := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = test.peer
		r.Header.Set("X-Forwarded-For", "203.0.113.1") // Anyone can send this.
		r.Header.Set(callerAddressHeader, test.claimed)
		r.Header.Set(webAppSecretHeader, test.secret)
		if got := callerAddress(r, secret); got != test.want {
			t.Errorf("%+v: got %s", test, got)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set(callerAddressHeader, "198.51.100.7")
	if got := callerAddress(r, ""); got == "198.51.100.7" {
		t.Error("without a secret, anyone can claim an address")
	}
}

func TestLimitedRoute(t *testing.T) {
	router := NewRouter(discard, map[string]Limit{"GET /": {Count: 1, Every: time.Minute}}, "")
	router.mux = http.NewServeMux()
	router.Handle("GET /", func(w http.ResponseWriter, _ *http.Request) error { return JSON(w, 200, nil) })
	for _, want := range []int{200, 429} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest("GET", "/", nil))
		if retry := response.Header().Get("Retry-After"); response.Code != want || (retry == "60") != (want == 429) {
			t.Errorf("got %d, retry after %q; want %d", response.Code, retry, want)
		}
	}
}
