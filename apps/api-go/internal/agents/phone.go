package agents

import (
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/phone"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

const phoneLabel = "dashchecker:agent-phone:v1"

// storedPhone is a number as it is stored. number is empty until it is needed.
type storedPhone struct {
	number        string // 233XXXXXXXXX
	ciphertext    []byte
	fingerprint   []byte
	mask          string
	keyID         string
	formatVersion int32
}

func protectPhone(keys config.Keys, value string) (storedPhone, error) {
	number, ok := phone.Parse(value)
	if !ok {
		return storedPhone{}, httpx.BadRequest("Enter a valid Ghana phone number")
	}
	ciphertext, err := seal.Encrypt(keys.AgentPhoneEncryption, phoneLabel, number)
	return storedPhone{
		number:        number,
		ciphertext:    ciphertext,
		fingerprint:   seal.Fingerprint(keys.AgentPhoneFingerprint, phoneLabel, number),
		mask:          phone.Mask(number),
		keyID:         "master-key:v1",
		formatVersion: 1,
	}, err
}

func readPhone(f *httpx.Fields) string {
	return f.Text("phone", httpx.MaxLength(24), httpx.MinLength(10))
}
