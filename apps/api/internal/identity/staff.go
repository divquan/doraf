package identity

import (
	"context"
	"crypto/sha256"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api/internal/identity/identitydb"
	"github.com/divquan/doraf/apps/api/internal/operations"
	"github.com/divquan/doraf/apps/api/internal/platform/db"
	"github.com/divquan/doraf/apps/api/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api/internal/platform/seal"
)

// Routes adds passkey sign-in and staff management.
func (s *Service) Routes(router *httpx.Router) {
	const passkeys = "POST /v1/internal-auth/passkeys/"
	router.Handle(passkeys+"registration/options", s.startRegistration)
	router.Handle(passkeys+"registration/verify", s.finishRegistration)
	router.Handle(passkeys+"authentication/options", s.startSignIn)
	router.Handle(passkeys+"authentication/verify", s.finishSignIn)
	router.Handle("GET /v1/internal-auth/session", s.Staff(session, Administrator, Support))
	router.Handle("POST /v1/internal-auth/logout", s.Staff(s.signOut, Administrator, Support))
	router.Handle("POST /v1/admin/internal-users", s.Staff(s.invite, Administrator))
	router.Handle("POST /v1/admin/internal-users/{userId}/enrollment-tokens", s.Staff(s.reissue, Administrator))
}

var errEnrollment = httpx.Unauthorized("Enrollment is unavailable")

type registration struct{ token, name string }

func (s *Service) startRegistration(w http.ResponseWriter, r *http.Request) error {
	body, err := httpx.Body(r, func(f *httpx.Fields) registration {
		return registration{
			f.Text("enrollmentToken", httpx.Matches(bearerToken)),
			f.Text("credentialName", httpx.NotBlank(), httpx.Length(1, 80)),
		}
	})
	if err != nil {
		return err
	}
	enrollment, err := s.queries.GetEnrollment(r.Context(), identitydb.GetEnrollmentParams{
		Fingerprint: s.enrollmentFingerprint(body.token), BootstrapHash: bootstrapHash(body.token),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return errEnrollment
	} else if err != nil {
		return err
	}
	existing, err := s.queries.ListPasskeys(r.Context(), enrollment.UserID)
	if err != nil {
		return err
	}
	options := s.creationOptions(enrollment.UserID, enrollment.DisplayName, existing)
	ceremonyID, err := s.queries.CreateRegistrationCeremony(r.Context(), identitydb.CreateRegistrationCeremonyParams{
		UserID: enrollment.UserID, TokenID: enrollment.TokenID, Challenge: options.Challenge,
		CredentialName: strings.TrimSpace(body.name), ExpiresAt: s.challengeEnds(),
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, ceremonyStarted[creationOptions]{ceremonyID, options})
}

type ceremonyStarted[Options any] struct {
	CeremonyID string  `json:"ceremonyId"`
	Options    Options `json:"options"`
}

type answer struct {
	ceremonyID string
	response   jsontext.Value
}

func readAnswer(f *httpx.Fields) answer { return answer{f.ID("ceremonyId"), f.Object("response")} }

func (s *Service) finishRegistration(w http.ResponseWriter, r *http.Request) error {
	body, err := httpx.Body(r, readAnswer)
	if err != nil {
		return err
	}
	ctx := r.Context()
	ceremony, err := s.queries.GetRegistrationCeremony(ctx, body.ceremonyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errEnrollment
	} else if err != nil {
		return err
	}
	passkey, err := s.newPasskey(body.response, ceremony.Challenge)
	if err != nil {
		return errors.Join(
			&httpx.Error{Status: http.StatusBadRequest, Message: "Passkey registration could not be verified", Cause: err},
			s.queries.FailCeremony(ctx, body.ceremonyID))
	}
	passkey.InternalUserID, passkey.Name = ceremony.UserID, ceremony.CredentialName

	_, err = db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		queries := s.queries.WithTx(tx)
		if err := one(queries.ConsumeCeremony(ctx, body.ceremonyID)); err != nil {
			return none, err
		}
		if err := one(queries.ConsumeEnrollmentToken(ctx, ceremony.TokenID)); err != nil {
			return none, err
		}
		passkeyID, err := queries.CreatePasskey(ctx, passkey)
		if err != nil {
			return none, err
		}
		actor := operations.Actor{ID: ceremony.UserID, Role: ceremony.Role, Strength: "PHISHING_RESISTANT"}
		return none, operations.Audit(ctx, tx, actor, operations.AuditEvent{
			Action: "INTERNAL_PASSKEY_REGISTERED", EntityType: "INTERNAL_CREDENTIAL", EntityID: passkeyID,
			Reason:   "Registered passkey: " + ceremony.CredentialName,
			Metadata: map[string]any{"deviceType": passkey.DeviceType, "backedUp": passkey.BackedUp},
		})
	})
	switch {
	case errors.Is(err, errUsed):
		return errEnrollment
	case db.Violates(err, "internal_credential_credential_id_key"):
		return httpx.Conflict("Passkey is already registered")
	case err != nil:
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]bool{"registered": true})
}

// errUsed means another request got there first.
var errUsed = errors.New("already used")

func one(rows int64, err error) error {
	if err == nil && rows != 1 {
		return errUsed
	}
	return err
}

func (s *Service) startSignIn(w http.ResponseWriter, r *http.Request) error {
	options := s.requestOptions()
	ceremonyID, err := s.queries.CreateAuthenticationCeremony(r.Context(), identitydb.CreateAuthenticationCeremonyParams{
		Challenge: options.Challenge, ExpiresAt: s.challengeEnds(),
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, ceremonyStarted[requestOptions]{ceremonyID, options})
}

func (s *Service) finishSignIn(w http.ResponseWriter, r *http.Request) error {
	body, err := httpx.Body(r, readAnswer)
	if err != nil {
		return err
	}
	ctx := r.Context()
	refuse := func(cause error) error {
		return errors.Join(
			&httpx.Error{Status: http.StatusUnauthorized, Message: "Authentication failed", Cause: cause},
			s.queries.FailCeremony(ctx, body.ceremonyID))
	}
	ceremony, err := s.queries.GetAuthenticationCeremony(ctx, identitydb.GetAuthenticationCeremonyParams{
		ID: body.ceremonyID, CredentialID: credentialID(body.response),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return refuse(nil)
	} else if err != nil {
		return err
	}
	use, err := s.checkPasskey(body.response, ceremony)
	if err != nil {
		return refuse(err)
	}

	token, expiresAt := seal.Token(), time.Now().Add(s.settings.SessionTTL)
	_, err = db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		queries := s.queries.WithTx(tx)
		if err := one(queries.ConsumeCeremony(ctx, body.ceremonyID)); err != nil {
			return none, err
		}
		if err := one(queries.UsePasskey(ctx, use)); err != nil {
			return none, err
		}
		return none, queries.CreateSession(ctx, identitydb.CreateSessionParams{
			InternalUserID: &ceremony.UserID, TokenFingerprint: sessionFingerprint(s.keys, token),
			AuthenticationStrength: "PHISHING_RESISTANT", ExpiresAt: expiresAt,
		})
	})
	if errors.Is(err, errUsed) {
		return httpx.Unauthorized("Authentication failed")
	} else if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expiresAt"`
		User      operator  `json:"user"`
	}{token, expiresAt, operator{ceremony.UserID, ceremony.DisplayName, ceremony.Role}})
}

type operator struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
}

func session(w http.ResponseWriter, _ *http.Request, staff Staff) error {
	return httpx.JSON(w, http.StatusOK, map[string]operator{
		"operator": {staff.ID, staff.Name, staff.Role},
	})
}

func (s *Service) signOut(w http.ResponseWriter, r *http.Request, staff Staff) error {
	if err := s.SignOut(r.Context(), staff.SessionID); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]bool{"loggedOut": true})
}

// Reason reads why a member of staff is making a change.
func Reason(f *httpx.Fields) string {
	return strings.TrimSpace(f.Text("reason", httpx.NotBlank(), httpx.Length(5, 500)))
}

type invitation struct{ name, role, reason string }

func (s *Service) invite(w http.ResponseWriter, r *http.Request, staff Staff) error {
	body, err := httpx.Body(r, func(f *httpx.Fields) invitation {
		return invitation{
			f.Text("displayName", httpx.NotBlank(), httpx.Length(1, 120)),
			f.OneOf("role", Support, Administrator),
			Reason(f),
		}
	})
	if err != nil {
		return err
	}
	ctx := r.Context()
	enrolled, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (Enrollment, error) {
		enrolled, err := s.createUser(ctx, tx, body.name, body.role, &staff.ID)
		if err != nil {
			return enrolled, err
		}
		return enrolled, operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
			Action: "INTERNAL_USER_INVITED", EntityType: "INTERNAL_USER", EntityID: enrolled.UserID,
			Reason: body.reason, Metadata: map[string]string{"role": body.role},
		})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, enrolled)
}

func (s *Service) reissue(w http.ResponseWriter, r *http.Request, staff Staff) error {
	userID, err := httpx.PathID(r, "userId")
	if err != nil {
		return err
	}
	reason, err := httpx.Body(r, Reason)
	if err != nil {
		return err
	}
	ctx := r.Context()
	enrolled, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none Enrollment, err error) {
		queries := s.queries.WithTx(tx)
		_, err = queries.LockActiveInternalUser(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return none, httpx.NotFound("Internal user is unavailable")
		} else if err != nil {
			return none, err
		}
		if err := queries.ReplaceEnrollmentToken(ctx, userID); err != nil {
			return none, err
		}
		enrolled, err := s.createEnrollment(ctx, tx, userID, &staff.ID)
		if err != nil {
			return none, err
		}
		return enrolled, operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
			Action: "INTERNAL_PASSKEY_ENROLLMENT_ISSUED", EntityType: "INTERNAL_USER", EntityID: userID,
			Reason: reason,
		})
	})
	if err != nil {
		return err
	}
	enrolled.UserID = ""
	return httpx.JSON(w, http.StatusCreated, enrolled)
}

// Enrollment lets one person register one passkey, once.
type Enrollment struct {
	UserID    string    `json:"userId,omitempty"`
	Role      string    `json:"role,omitempty"`
	Token     string    `json:"enrollmentToken"`
	ExpiresAt time.Time `json:"enrollmentExpiresAt"`
}

// Bootstrap creates the first administrator, and refuses once anyone exists. It
// needs the database and no keys, so its token is stored as a plain hash. That
// is safe because nobody can guess 256 random bits (ADR-0011).
func Bootstrap(ctx context.Context, connection *pgx.Conn, name string, validFor time.Duration) (enrolled Enrollment, err error) {
	err = pgx.BeginFunc(ctx, connection, func(tx pgx.Tx) error {
		queries := identitydb.New(tx)
		if err := queries.LockInternalUsers(ctx); err != nil {
			return err
		}
		if exists, err := queries.HasInternalUsers(ctx); err != nil {
			return err
		} else if exists {
			return errors.New("a member of staff already exists; ask an administrator for an invitation")
		}
		userID, err := queries.CreateInternalUser(ctx, identitydb.CreateInternalUserParams{
			DisplayName: name, Role: Administrator,
		})
		if err != nil {
			return err
		}
		enrolled = Enrollment{userID, Administrator, seal.Token(), time.Now().Add(validFor)}
		return queries.CreateEnrollmentToken(ctx, identitydb.CreateEnrollmentTokenParams{
			InternalUserID: userID, TokenFingerprint: bootstrapHash(enrolled.Token), ExpiresAt: enrolled.ExpiresAt,
		})
	})
	return enrolled, err
}

func bootstrapHash(token string) []byte {
	hash := sha256.Sum256([]byte("dashchecker:internal-bootstrap:v1\x00" + token))
	return hash[:]
}

func (s *Service) createUser(ctx context.Context, tx pgx.Tx, name, role string, creator *string) (Enrollment, error) {
	userID, err := s.queries.WithTx(tx).CreateInternalUser(ctx, identitydb.CreateInternalUserParams{
		DisplayName: strings.TrimSpace(name), Role: role,
	})
	if err != nil {
		return Enrollment{}, err
	}
	return s.createEnrollment(ctx, tx, userID, creator)
}

func (s *Service) createEnrollment(ctx context.Context, tx pgx.Tx, userID string, creator *string) (Enrollment, error) {
	enrolled := Enrollment{UserID: userID, Token: seal.Token(), ExpiresAt: time.Now().Add(s.settings.EnrollmentTTL)}
	return enrolled, s.queries.WithTx(tx).CreateEnrollmentToken(ctx, identitydb.CreateEnrollmentTokenParams{
		InternalUserID: userID, CreatedBy: creator,
		TokenFingerprint: s.enrollmentFingerprint(enrolled.Token), ExpiresAt: enrolled.ExpiresAt,
	})
}

func (s *Service) enrollmentFingerprint(token string) []byte {
	return seal.Fingerprint(s.keys.EnrollmentFingerprint, "dashchecker:internal-enrollment:v1", token)
}
