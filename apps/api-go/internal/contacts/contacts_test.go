package contacts

import (
	"testing"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
)

func TestContacts(t *testing.T) {
	keys := config.Keys{ContactEncryption: make([]byte, 32), ContactFingerprint: make([]byte, 32)}
	for value, mask := range map[string]string{
		"a@example.com": "a••@example.com", "buyer@example.com": "b••••@example.com",
		"a.very.long.name@example.com": "a••••@example.com",
	} {
		stored, err := Protect(keys, DeliveryEmail, value)
		if err != nil || *stored.Mask != mask {
			t.Errorf("%s: %s, %v", value, *stored.Mask, err)
		}
		if read, err := Read(keys, DeliveryEmail, stored.Ciphertext); read != value || err != nil {
			t.Errorf("%q, %v", read, err)
		}
		if _, err := Read(keys, PaymentEmail, stored.Ciphertext); err == nil {
			t.Error("read one kind of contact as another")
		}
	}
	if stored, _ := Protect(keys, DeliveryPhone, "233241234567"); *stored.Mask != "+233 •• ••• 4567" {
		t.Error(*stored.Mask)
	}
}
