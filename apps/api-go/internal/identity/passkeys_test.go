package identity

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"github.com/divquan/doraf/apps/api-go/internal/identity/identitydb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
)

const (
	present  = 0x01
	verified = 0x04
	backedUp = 0x08 | 0x10
)

type assertion struct {
	origin, challenge, relyingParty string
	flags                           byte
	counter                         uint32
}

// sign answers a challenge the way a passkey does.
func sign(t *testing.T, key *ecdsa.PrivateKey, use assertion) jsontext.Value {
	t.Helper()
	encode := base64.RawURLEncoding.EncodeToString
	client, _ := json.Marshal(map[string]string{
		"type": "webauthn.get", "challenge": use.challenge, "origin": use.origin,
	})
	party := sha256.Sum256([]byte(use.relyingParty))
	data := binary.BigEndian.AppendUint32(append(party[:], use.flags), use.counter)
	clientHash := sha256.Sum256(client)
	signed := sha256.Sum256(append(data, clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, key, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	id := encode([]byte("a passkey"))
	response, _ := json.Marshal(map[string]any{
		"id": id, "rawId": id, "type": "public-key",
		"response": map[string]string{
			"clientDataJSON": encode(client), "authenticatorData": encode(data), "signature": encode(signature),
		},
	})
	return response
}

func TestCheckPasskey(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, _ := key.PublicKey.Bytes()
	// COSE: key type 2 (EC2), algorithm -7 (ES256), curve 1 (P-256), x, y.
	public := append([]byte{0xa5, 1, 2, 3, 0x26, 0x20, 1, 0x21, 0x58, 32}, point[1:33]...)
	public = append(append(public, 0x22, 0x58, 32), point[33:]...)

	service := &Service{settings: config.Internal{
		RelyingPartyID: "admin.example.com", Origin: "https://admin.example.com",
	}}
	good := assertion{"https://admin.example.com", "the challenge", "admin.example.com", present | verified, 0}
	with := func(change func(*assertion)) assertion {
		changed := good
		change(&changed)
		return changed
	}
	for name, test := range map[string]struct {
		use    assertion
		stored int64
		ok     bool
	}{
		"good":                   {good, 0, true},
		"a counter that grew":    {with(func(a *assertion) { a.counter = 6 }), 5, true},
		"a counter that stayed":  {with(func(a *assertion) { a.counter = 5 }), 5, false},
		"a counter that is gone": {good, 5, false},
		"no fingerprint or PIN":  {with(func(a *assertion) { a.flags = present }), 0, false},
		"another challenge":      {with(func(a *assertion) { a.challenge = "another" }), 0, false},
		"another origin":         {with(func(a *assertion) { a.origin = "https://evil.example.com" }), 0, false},
		"another relying party":  {with(func(a *assertion) { a.relyingParty = "example.com" }), 0, false},
	} {
		ceremony := identitydb.GetAuthenticationCeremonyRow{
			Challenge: "the challenge", PublicKey: public, Counter: test.stored,
		}
		got, err := service.checkPasskey(sign(t, key, test.use), ceremony)
		if (err == nil) != test.ok || test.ok && got.Counter != int64(test.use.counter) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}

	ceremony := identitydb.GetAuthenticationCeremonyRow{Challenge: "the challenge", PublicKey: public}
	synced := sign(t, key, with(func(a *assertion) { a.flags |= backedUp }))
	if got, err := service.checkPasskey(synced, ceremony); err != nil || !got.BackedUp {
		t.Errorf("a synced passkey: %+v, %v", got, err)
	}
	stranger, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if _, err := service.checkPasskey(sign(t, stranger, good), ceremony); err == nil {
		t.Error("another key was accepted")
	}
}
