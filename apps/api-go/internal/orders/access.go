package orders

import (
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"strings"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

// A buyer has no account. Whoever checked out gets a signed token, and needs it
// to pay again or to see the vouchers.
const accessLabel = "dashchecker:checkout-access:v1"

type accessPass struct {
	Version        int    `json:"v"`
	OrderReference string `json:"orderReference"`
	ExpiresAt      int64  `json:"expiresAt"` // in milliseconds
}

func (s *Service) grantAccess(reference string, expiresAt time.Time) (string, error) {
	pass, err := json.Marshal(accessPass{1, reference, expiresAt.UnixMilli()})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(pass)
	return payload + "." + base64.RawURLEncoding.EncodeToString(s.signAccess(payload)), nil
}

func (s *Service) signAccess(payload string) []byte {
	return seal.Fingerprint(s.settings.Keys.SessionFingerprint, accessLabel, payload)
}

// hasAccess reports whether the request has a valid token for this order.
func (s *Service) hasAccess(r *http.Request, reference string) bool {
	payload, signature, _ := strings.Cut(r.Header.Get("X-Checkout-Token"), ".")
	given, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !seal.Equal(given, s.signAccess(payload)) {
		return false
	}
	var pass accessPass
	content, err := base64.RawURLEncoding.DecodeString(payload)
	return err == nil && json.Unmarshal(content, &pass) == nil && pass.Version == 1 &&
		pass.OrderReference == reference && time.Now().UnixMilli() < pass.ExpiresAt
}
