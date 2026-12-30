package httpx

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

// Limit allows Count requests in each period, counted from the first one.
type Limit struct {
	Count int
	Every time.Duration
}

// Limiter counts in memory, which is exact because the API is one process.
type Limiter struct {
	mutex   sync.Mutex
	windows map[limitKey]*window
	swept   time.Time
	now     func() time.Time
}

type limitKey struct{ rule, who string }

type window struct {
	count int
	ends  time.Time
}

// maxWindows bounds memory to about 5 MB if someone calls from many addresses.
const maxWindows = 20_000

func NewLimiter() *Limiter {
	return &Limiter{windows: map[limitKey]*window{}, now: time.Now}
}

// Allow counts one use of rule by who, and refuses it beyond the limit.
func (l *Limiter) Allow(rule, who string, limit Limit) error {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	now := l.now()
	key := limitKey{rule, who}
	current := l.windows[key]
	if current == nil || !now.Before(current.ends) {
		l.makeRoom(now)
		current = &window{ends: now.Add(limit.Every)}
		l.windows[key] = current
	}
	if current.count >= limit.Count {
		return &Error{
			Status:     http.StatusTooManyRequests,
			Message:    "Too many requests. Wait a little, then try again.",
			RetryAfter: current.ends.Sub(now),
		}
	}
	current.count++
	return nil
}

func (l *Limiter) makeRoom(now time.Time) {
	if now.Sub(l.swept) >= time.Minute {
		l.swept = now
		for key, window := range l.windows {
			if !now.Before(window.ends) {
				delete(l.windows, key)
			}
		}
	}
	for key := range l.windows { // In random order.
		if len(l.windows) < maxWindows {
			return
		}
		delete(l.windows, key)
	}
}

const (
	webAppSecretHeader  = "X-Dashchecker-Web-App-Secret"
	callerAddressHeader = "X-Dashchecker-Caller-Address"
)

// callerAddress is who made the request. A web app calls for many people, so it
// sends their address and proves itself with the shared secret. Nobody else is
// believed. One IPv6 customer owns a whole /64, so that counts as one address.
func callerAddress(r *http.Request, webAppSecret string) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	given := r.Header.Get(webAppSecretHeader)
	if webAppSecret != "" && subtle.ConstantTimeCompare([]byte(given), []byte(webAppSecret)) == 1 {
		if _, err := netip.ParseAddr(r.Header.Get(callerAddressHeader)); err == nil {
			host = r.Header.Get(callerAddressHeader)
		}
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if address = address.Unmap().WithZone(""); address.Is6() {
		return netip.PrefixFrom(address, 64).Masked().String()
	}
	return address.String()
}
