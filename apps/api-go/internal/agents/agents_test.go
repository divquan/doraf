package agents

import (
	"testing"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
)

func TestProtectPhone(t *testing.T) {
	key := make(config.Key, 32)
	keys := config.Keys{AgentPhoneEncryption: key, AgentPhoneFingerprint: key}
	for value, want := range map[string]string{
		"024 123 4567": "233241234567", "+233 24-123-4567": "233241234567", "233241234567": "233241234567",
		"241234567": "", "02412345678": "", "0044 20 7946 0000": "", "": "",
	} {
		got, err := ProtectPhone(keys, value)
		if got.Number != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", value, got.Number, err)
		}
		if want != "" && got.Mask != "+233 •• ••• 4567" {
			t.Errorf("mask %q", got.Mask)
		}
	}
}

func TestStorefrontAddress(t *testing.T) {
	for root, want := range map[string]string{
		"https://dashchecker.app":     "https://ama.dashchecker.app",
		"https://www.dashchecker.app": "https://ama.dashchecker.app",
		"https://dashchecker.com.gh":  "https://ama.dashchecker.com.gh",
		"http://localhost:3003":       "http://ama.localhost:3003",
		"http://127.0.0.1:3003":       "http://ama.localhost:3003",
	} {
		if got := storefrontAddress(root, "ama"); got != want {
			t.Errorf("%s: %s", root, got)
		}
	}
}
