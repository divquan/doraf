// Package contacts encrypts the phone numbers and email addresses of buyers.
package contacts

import (
	"strings"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/phone"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

// Kind is what a contact is for. One kind cannot be read as another.
type Kind string

const (
	DeliveryPhone Kind = "phone:delivery"
	DeliveryEmail Kind = "email:delivery"
	// PaymentEmail is made up, because Paystack insists on an address.
	PaymentEmail Kind = "email:synthetic"
)

// The format is already in the database, so it must not change.
const (
	KeyID         = "order-contact-master-key:v1"
	FormatVersion = 1
)

func (k Kind) label() string { return "dashchecker:order-contact:" + string(k) + ":v1" }

// Protected is a contact as it is stored. All of it is empty for no contact.
type Protected struct {
	Ciphertext  []byte
	Fingerprint []byte // finds a contact without decrypting any
	Mask        *string
}

func Protect(keys config.Keys, kind Kind, value string) (Protected, error) {
	ciphertext, err := seal.Encrypt(keys.ContactEncryption, kind.label(), value)
	mask := maskEmail(value)
	if kind == DeliveryPhone {
		mask = phone.Mask(value)
	}
	return Protected{ciphertext, seal.Fingerprint(keys.ContactFingerprint, kind.label(), value), &mask}, err
}

func Read(keys config.Keys, kind Kind, ciphertext []byte) (string, error) {
	return seal.Decrypt(keys.ContactEncryption, kind.label(), ciphertext)
}

func maskEmail(value string) string {
	local, domain, _ := strings.Cut(value, "@")
	if local == "" {
		return "••"
	}
	return local[:1] + strings.Repeat("•", min(4, max(2, len(local)-1))) + "@" + domain
}
