package agents

import (
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/phone"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

const phoneLabel = "dashchecker:agent-phone:v1"

// Phone is a number as it is stored. Number is empty until it is needed.
type Phone struct {
	Number        string // 233XXXXXXXXX
	Ciphertext    []byte
	Fingerprint   []byte
	Mask          string
	KeyID         string
	FormatVersion int32
}

// ProtectPhone refuses what is not a Ghanaian number.
func ProtectPhone(keys config.Keys, value string) (Phone, error) {
	number, ok := phone.Parse(value)
	if !ok {
		return Phone{}, httpx.BadRequest("Enter a valid Ghana phone number")
	}
	ciphertext, err := seal.Encrypt(keys.AgentPhoneEncryption, phoneLabel, number)
	return Phone{
		Number:        number,
		Ciphertext:    ciphertext,
		Fingerprint:   seal.Fingerprint(keys.AgentPhoneFingerprint, phoneLabel, number),
		Mask:          phone.Mask(number),
		KeyID:         "master-key:v1",
		FormatVersion: 1,
	}, err
}

func readPhone(f *httpx.Fields) string {
	return f.Text("phone", httpx.MaxLength(24), httpx.MinLength(10))
}
