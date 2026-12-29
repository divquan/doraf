package identity

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"

	"github.com/divquan/doraf/apps/api-go/internal/identity/identitydb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

type option struct {
	ID         string   `json:"id"`
	Type       string   `json:"type"`
	Transports []string `json:"transports,omitempty"`
}

type algorithm struct {
	Algorithm webauthncose.COSEAlgorithmIdentifier `json:"alg"`
	Type      protocol.CredentialType              `json:"type"`
}

// algorithms are the key types accepted, most wanted first.
var algorithms = []algorithm{
	{webauthncose.AlgEdDSA, protocol.PublicKeyCredentialType},
	{webauthncose.AlgES256, protocol.PublicKeyCredentialType},
	{webauthncose.AlgRS256, protocol.PublicKeyCredentialType},
}

type relyingParty struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type passkeyUser struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}

type authenticatorSelection struct {
	ResidentKey        string `json:"residentKey"`
	RequireResidentKey bool   `json:"requireResidentKey"`
	UserVerification   string `json:"userVerification"`
}

// creationOptions tell a browser to make a passkey that is stored on the
// device and asks for a fingerprint, face, or PIN each time.
type creationOptions struct {
	Challenge              string                 `json:"challenge"`
	RelyingParty           relyingParty           `json:"rp"`
	User                   passkeyUser            `json:"user"`
	Algorithms             []algorithm            `json:"pubKeyCredParams"`
	Timeout                int64                  `json:"timeout"`
	Attestation            string                 `json:"attestation"`
	ExcludeCredentials     []option               `json:"excludeCredentials"`
	AuthenticatorSelection authenticatorSelection `json:"authenticatorSelection"`
	Extensions             map[string]bool        `json:"extensions"`
	Hints                  []string               `json:"hints"`
}

type requestOptions struct {
	Challenge        string `json:"challenge"`
	RelyingPartyID   string `json:"rpId"`
	Timeout          int64  `json:"timeout"`
	UserVerification string `json:"userVerification"`
}

func (s *Service) creationOptions(userID, name string, existing []identitydb.ListPasskeysRow) creationOptions {
	handle, _ := hex.DecodeString(strings.ReplaceAll(userID, "-", ""))
	exclude := make([]option, len(existing))
	for index, passkey := range existing {
		exclude[index] = option{passkey.ID, "public-key", passkey.Transports}
	}
	return creationOptions{
		Challenge:    seal.Token(),
		RelyingParty: relyingParty{s.settings.RelyingPartyID, s.settings.RelyingPartyName},
		User: passkeyUser{
			ID: base64.RawURLEncoding.EncodeToString(handle), Name: "internal-" + userID, DisplayName: name,
		},
		Algorithms:             algorithms,
		Timeout:                s.settings.ChallengeTTL.Milliseconds(),
		Attestation:            "none",
		ExcludeCredentials:     exclude,
		AuthenticatorSelection: authenticatorSelection{"required", true, "required"},
		Extensions:             map[string]bool{"credProps": true},
	}
}

func (s *Service) requestOptions() requestOptions {
	return requestOptions{
		seal.Token(), s.settings.RelyingPartyID, s.settings.ChallengeTTL.Milliseconds(), "required",
	}
}

// newPasskey checks what a browser made and returns what to store.
func (s *Service) newPasskey(response jsontext.Value, challenge string) (identitydb.CreatePasskeyParams, error) {
	var none identitydb.CreatePasskeyParams
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return none, err
	}
	accepted := make([]protocol.CredentialParameter, len(algorithms))
	for index, algorithm := range algorithms {
		accepted[index] = protocol.CredentialParameter{Type: algorithm.Type, Algorithm: algorithm.Algorithm}
	}
	_, err = parsed.Verify(challenge, s.settings.RelyingPartyID, []string{s.settings.Origin}, nil, nil,
		protocol.TopOriginExplicitVerificationMode, false, true, true, nil, accepted,
		protocol.AttestationPolicy{}, protocol.SignaturePolicy{})
	if err != nil {
		return none, err
	}
	made := parsed.Response.AttestationObject.AuthData
	deviceType := "singleDevice"
	if made.Flags.HasBackupEligible() {
		deviceType = "multiDevice"
	}
	transports := []string{}
	for _, transport := range parsed.Response.Transports {
		transports = append(transports, string(transport))
	}
	return identitydb.CreatePasskeyParams{
		CredentialID: base64.RawURLEncoding.EncodeToString(made.AttData.CredentialID),
		PublicKey:    made.AttData.CredentialPublicKey,
		Counter:      int64(made.Counter),
		Transports:   slices.Compact(slices.Sorted(slices.Values(transports))),
		DeviceType:   deviceType,
		BackedUp:     made.Flags.HasBackupState(),
		Aaguid:       formatUUID(made.AttData.AAGUID),
	}, nil
}

// checkPasskey proves that the caller holds the private key right now.
func (s *Service) checkPasskey(response jsontext.Value, ceremony identitydb.GetAuthenticationCeremonyRow) (identitydb.UsePasskeyParams, error) {
	var none identitydb.UsePasskeyParams
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return none, err
	}
	err = parsed.Verify(ceremony.Challenge, s.settings.RelyingPartyID, "", []string{s.settings.Origin}, nil, nil,
		protocol.TopOriginExplicitVerificationMode, false, true, true, ceremony.PublicKey,
		protocol.SignaturePolicy{})
	if err != nil {
		return none, err
	}
	used := parsed.Response.AuthenticatorData
	counter := int64(used.Counter)
	// A counter that does not grow means the key was copied. Passkeys that sync
	// between devices always send zero.
	if (counter > 0 || ceremony.Counter > 0) && counter <= ceremony.Counter {
		return none, errors.New("the passkey counter did not grow")
	}
	return identitydb.UsePasskeyParams{
		ID: ceremony.PasskeyID, Counter: counter, BackedUp: used.Flags.HasBackupState(),
	}, nil
}

func credentialID(response jsontext.Value) string {
	var credential struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(response, &credential) // No ID matches no passkey.
	return strings.ReplaceAll(credential.ID, "\x00", "")
}

func formatUUID(value []byte) string {
	text := hex.EncodeToString(value)
	return strings.Join([]string{text[:8], text[8:12], text[12:16], text[16:20], text[20:]}, "-")
}

func (s *Service) challengeEnds() time.Time { return time.Now().Add(s.settings.ChallengeTTL) }
