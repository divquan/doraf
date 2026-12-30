package seal

import (
	"bytes"
	"encoding/hex"
	"regexp"
	"testing"
)

func key(value byte) []byte { return bytes.Repeat([]byte{value}, 32) }

// If this fails, the stored format changed, and data already in a database
// cannot be read.
func TestReadsStoredValues(t *testing.T) {
	const label = "dashchecker:agent-phone:v1"
	stored, _ := hex.DecodeString(
		"3b0cf6d7e1d1af28ece92f4177ec6467cef3a6b16a28c9627bcf45a3c8477ddf7bc54f6a45e8e3aa")
	if got, err := Decrypt(key(1), label, stored); got != "233241234567" || err != nil {
		t.Errorf("decrypt: %q, %v", got, err)
	}
	for _, test := range []struct {
		key                byte
		label, value, want string
	}{
		{2, label, "233241234567", "04a89e169be27e7c41ef6d41ac01167ffbc4d52133cf3a5dfc4626aaa2393635"},
		{3, "dashchecker:agent-otp:v1", "8b7ea9a8-9f7e-4f1e-8d0a-1f6b1c1f7a11\x00012345",
			"992cc841f868178ec0f0b2eb0e68815607ad7bb720143efbda0e05c4b5730124"},
		{3, "dashchecker:agent-registration:v1", "token",
			"e167103dd9b07c55750389b63f1b9282692a53cd7ff8930c2399e2ffe872cedd"},
	} {
		if got := hex.EncodeToString(Fingerprint(key(test.key), test.label, test.value)); got != test.want {
			t.Errorf("%s: %s", test.label, got)
		}
	}
}

func TestEncrypt(t *testing.T) {
	first, err := Encrypt(key(1), "label", "value")
	if err != nil {
		t.Fatal(err)
	}
	second, _ := Encrypt(key(1), "label", "value")
	if bytes.Equal(first, second) {
		t.Error("two encryptions are the same")
	}
	if got, err := Decrypt(key(1), "label", first); got != "value" || err != nil {
		t.Errorf("%q, %v", got, err)
	}
	changed := append([]byte{}, first...)
	changed[len(changed)-1] ^= 1
	for name, attempt := range map[string]func() (string, error){
		"another label": func() (string, error) { return Decrypt(key(1), "other", first) },
		"another key":   func() (string, error) { return Decrypt(key(2), "label", first) },
		"changed":       func() (string, error) { return Decrypt(key(1), "label", changed) },
		"cut short":     func() (string, error) { return Decrypt(key(1), "label", first[:20]) },
	} {
		if got, err := attempt(); err == nil || got != "" {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestToken(t *testing.T) {
	if token := Token(); !regexp.MustCompile(`^[\w-]{43}$`).MatchString(token) || token == Token() {
		t.Error(token)
	}
}
