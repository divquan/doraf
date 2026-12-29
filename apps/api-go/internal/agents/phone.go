package agents

import (
	"regexp"
	"strings"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

const phoneLabel = "dashchecker:agent-phone:v1"

// phone is a number as it is stored. number is empty until it is needed.
type phone struct {
	number        string // 233XXXXXXXXX
	ciphertext    []byte
	fingerprint   []byte
	mask          string
	keyID         string
	formatVersion int32
}

var (
	notDigits   = regexp.MustCompile(`[^0-9]`)
	ghanaNumber = regexp.MustCompile(`^233\d{9}$`)
)

func protectPhone(keys config.Keys, value string) (phone, error) {
	number := notDigits.ReplaceAllString(value, "")
	if local, ok := strings.CutPrefix(number, "0"); ok {
		number = "233" + local
	}
	if !ghanaNumber.MatchString(number) {
		return phone{}, httpx.BadRequest("Enter a valid Ghana phone number")
	}
	ciphertext, err := seal.Encrypt(keys.AgentPhoneEncryption, phoneLabel, number)
	return phone{
		number:        number,
		ciphertext:    ciphertext,
		fingerprint:   seal.Fingerprint(keys.AgentPhoneFingerprint, phoneLabel, number),
		mask:          "+233 •• ••• " + number[len(number)-4:],
		keyID:         "master-key:v1",
		formatVersion: 1,
	}, err
}

func readPhone(f *httpx.Fields) string {
	return f.Text("phone", httpx.MaxLength(24), httpx.MinLength(10))
}
