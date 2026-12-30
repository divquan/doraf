package agents

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/agents/agentsdb"
	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

const (
	registering = "AGENT_REGISTRATION"
	signingIn   = "AGENT_SIGN_IN"
	withdrawing = "AGENT_WITHDRAWAL"
)

// codesPerPhone stops anyone from flooding a phone, or our SMS bill, by calling
// from many addresses.
var codesPerPhone = httpx.Limit{Count: 10, Every: time.Hour}

type codeSent struct {
	ChallengeID string    `json:"challengeId"`
	ExpiresAt   time.Time `json:"expiresAt"`
	PhoneMask   string    `json:"phoneMask"`
}

// allowCode runs before anything depends on whether an account exists.
func (s *Service) allowCode(to storedPhone) error {
	return s.codes.Allow("code", string(to.fingerprint), codesPerPhone)
}

// phoneFrom reads the number to send a code to, and the agent who has it.
func (s *Service) phoneFrom(r *http.Request) (to storedPhone, agentID *string, err error) {
	value, err := httpx.Body(r, readPhone)
	if err != nil {
		return to, nil, err
	}
	if to, err = protectPhone(s.config.Keys, value); err != nil {
		return to, nil, err
	}
	if err := s.allowCode(to); err != nil {
		return to, nil, err
	}
	found, err := s.queries.FindAgentByPhone(r.Context(), to.fingerprint)
	if errors.Is(err, pgx.ErrNoRows) {
		return to, nil, nil
	}
	return to, &found, err
}

func (s *Service) startRegistration(w http.ResponseWriter, r *http.Request) error {
	to, agentID, err := s.phoneFrom(r)
	if err != nil {
		return err
	}
	if agentID != nil {
		return errPhoneTaken
	}
	return s.sendCode(w, r, registering, to, nil)
}

var errPhoneTaken = httpx.Conflict("An agent account already exists for this phone number")

func (s *Service) startLogin(w http.ResponseWriter, r *http.Request) error {
	to, agentID, err := s.phoneFrom(r)
	if err != nil {
		return err
	}
	if agentID == nil { // Answer as if there were an account.
		return httpx.JSON(w, http.StatusCreated, codeSent{newID(), time.Now().Add(s.config.Agents.OTPTTL), to.mask})
	}
	return s.sendCode(w, r, signingIn, to, agentID)
}

func (s *Service) startWithdrawal(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	row, err := s.queries.GetAgentPhone(r.Context(), agent.ID)
	if err != nil {
		return err
	}
	number, err := seal.Decrypt(s.config.Keys.AgentPhoneEncryption, phoneLabel, row.PhoneCiphertext)
	if err != nil {
		return fmt.Errorf("decrypt the phone number of agent %s: %w", agent.ID, err)
	}
	to := storedPhone{number, row.PhoneCiphertext, row.PhoneFingerprint, row.PhoneMask, row.EncryptionKeyID, row.FormatVersion}
	if err := s.allowCode(to); err != nil {
		return err
	}
	return s.sendCode(w, r, withdrawing, to, &agent.ID)
}

// sendCode replaces any earlier code for the same purpose.
func (s *Service) sendCode(w http.ResponseWriter, r *http.Request, purpose string, to storedPhone, agentID *string) error {
	if s.sms == nil && s.config.Production {
		return httpx.Unavailable("SMS delivery is not configured", nil)
	}
	number, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", number)
	sent := codeSent{newID(), time.Now().Add(s.config.Agents.OTPTTL), to.mask}
	ctx := r.Context()
	_, err = db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		queries := s.queries.WithTx(tx)
		err = queries.CancelChallenges(ctx, agentsdb.CancelChallengesParams{
			PhoneFingerprint: to.fingerprint, Purpose: purpose,
		})
		if err != nil {
			return none, err
		}
		return none, queries.CreateChallenge(ctx, agentsdb.CreateChallengeParams{
			ID: sent.ChallengeID, Purpose: purpose, AgentID: agentID,
			PhoneCiphertext: to.ciphertext, PhoneFingerprint: to.fingerprint, PhoneMask: to.mask,
			EncryptionKeyID: to.keyID, FormatVersion: to.formatVersion,
			VerifierFingerprint: s.codeFingerprint(sent.ChallengeID, code),
			MaxAttempts:         int32(s.config.Agents.OTPMaxAttempts), ExpiresAt: sent.ExpiresAt,
		})
	})
	if err != nil {
		return err
	}
	if s.sms == nil {
		s.logger.Info("development verification code", slog.String("phone", to.mask), slog.String("code", code))
		return httpx.JSON(w, http.StatusCreated, sent)
	}
	text := fmt.Sprintf("Your Dashchecker verification code is %s. It expires in %d minutes. Do not share this code.",
		code, int(s.config.Agents.OTPTTL.Minutes()))
	if _, err := s.sms.Send(ctx, to.number, text, ""); err != nil {
		return httpx.Unavailable("The verification code could not be sent. Try again.", err)
	}
	return httpx.JSON(w, http.StatusCreated, sent)
}

func (s *Service) codeFingerprint(challengeID, code string) []byte {
	return seal.Fingerprint(s.config.Keys.OTPFingerprint, "dashchecker:agent-otp:v1", challengeID+"\x00"+code)
}

func (s *Service) completionFingerprint(token string) []byte {
	return seal.Fingerprint(s.config.Keys.OTPFingerprint, "dashchecker:agent-registration:v1", token)
}

type codeAnswer struct{ challengeID, code string }

var sixDigits = regexp.MustCompile(`^\d{6}$`)

func readCode(f *httpx.Fields) codeAnswer {
	return codeAnswer{f.ID("challengeId"), f.Text("code", httpx.Matches(sixDigits))}
}

var errCode = httpx.Unauthorized("The verification code is invalid")

// checkCode counts an attempt and then compares. A code for a withdrawal only
// works for the agent who asked for it.
func (s *Service) checkCode(ctx context.Context, purpose string, answer codeAnswer, onlyAgentID *string) (agentID *string, err error) {
	challenge, err := s.queries.TryChallenge(ctx, agentsdb.TryChallengeParams{
		ID: answer.challengeID, Purpose: purpose, OnlyAgentID: onlyAgentID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errCode
	} else if err != nil {
		return nil, err
	}
	if !seal.Equal(challenge.VerifierFingerprint, s.codeFingerprint(answer.challengeID, answer.code)) {
		return nil, errCode
	}
	return challenge.AgentID, nil
}

// consume uses a code up, and only one request can.
func consume(ctx context.Context, queries *agentsdb.Queries, use agentsdb.ConsumeChallengeParams) error {
	rows, err := queries.ConsumeChallenge(ctx, use)
	if err == nil && rows != 1 {
		return errCode
	}
	return err
}

// verifyFor checks a code and returns a token that allows the next step.
func (s *Service) verifyFor(r *http.Request, purpose string, onlyAgentID *string, ttl time.Duration) (string, time.Time, error) {
	expiresAt := time.Now().Add(ttl)
	answer, err := httpx.Body(r, readCode)
	if err != nil {
		return "", expiresAt, err
	}
	if _, err := s.checkCode(r.Context(), purpose, answer, onlyAgentID); err != nil {
		return "", expiresAt, err
	}
	token := seal.Token()
	return token, expiresAt, consume(r.Context(), s.queries, agentsdb.ConsumeChallengeParams{
		ID: answer.challengeID, CompletionTokenFingerprint: s.completionFingerprint(token),
		CompletionExpiresAt: &expiresAt,
	})
}

func (s *Service) verifyRegistration(w http.ResponseWriter, r *http.Request) error {
	token, expiresAt, err := s.verifyFor(r, registering, nil, s.config.Agents.RegistrationTTL)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"registrationToken": token, "expiresAt": expiresAt})
}

func (s *Service) verifyWithdrawal(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	token, expiresAt, err := s.verifyFor(r, withdrawing, &agent.ID, s.config.Agents.OTPTTL)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"withdrawalToken": token, "expiresAt": expiresAt})
}

type signedIn struct {
	Token     string         `json:"token"`
	ExpiresAt time.Time      `json:"expiresAt"`
	Agent     identity.Agent `json:"agent"`
}

type registration struct{ token, name string }

func (s *Service) completeRegistration(w http.ResponseWriter, r *http.Request) error {
	body, err := httpx.Body(r, func(f *httpx.Fields) registration {
		return registration{
			f.Text("registrationToken", httpx.MaxLength(128), httpx.MinLength(32)),
			strings.TrimSpace(f.Text("name", httpx.MaxLength(120), httpx.MinLength(2))),
		}
	})
	if err != nil {
		return err
	}
	if utf8.RuneCountInString(body.name) < 2 {
		return httpx.BadRequest("name must be longer than or equal to 2 characters")
	}
	ctx := r.Context()
	result, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none signedIn, err error) {
		queries := s.queries.WithTx(tx)
		verified, err := queries.CompleteRegistration(ctx, s.completionFingerprint(body.token))
		if errors.Is(err, pgx.ErrNoRows) {
			return none, httpx.Unauthorized("Registration session is invalid")
		} else if err != nil {
			return none, err
		}
		tenantID, err := queries.CreateTenant(ctx)
		if err != nil {
			return none, err
		}
		agent, err := queries.CreateAgent(ctx, agentsdb.CreateAgentParams{
			TenantID: tenantID, Name: body.name, PhoneCiphertext: verified.PhoneCiphertext,
			PhoneFingerprint: verified.PhoneFingerprint, PhoneMask: verified.PhoneMask,
			EncryptionKeyID: verified.EncryptionKeyID, FormatVersion: verified.FormatVersion,
		})
		if err != nil {
			return none, err
		}
		if err := queries.CreateOnboarding(ctx, agent.ID); err != nil {
			return none, err
		}
		return s.signIn(ctx, tx, agentsdb.GetAgentRow(agent))
	})
	if db.Violates(err, "agent_phone_fingerprint_key") {
		return errPhoneTaken
	} else if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, result)
}

func (s *Service) signIn(ctx context.Context, tx pgx.Tx, agent agentsdb.GetAgentRow) (signedIn, error) {
	expiresAt := time.Now().Add(s.config.Agents.SessionTTL)
	token, err := s.people.SignInAgent(ctx, tx, agent.ID, expiresAt)
	return signedIn{token, expiresAt, identity.Agent{
		ID: agent.ID, TenantID: agent.TenantID, Name: agent.Name, PhoneMask: agent.PhoneMask, Status: agent.Status,
	}}, err
}

func (s *Service) verifyLogin(w http.ResponseWriter, r *http.Request) error {
	answer, err := httpx.Body(r, readCode)
	if err != nil {
		return err
	}
	ctx := r.Context()
	agentID, err := s.checkCode(ctx, signingIn, answer, nil)
	if err != nil {
		return err
	}
	if agentID == nil {
		return errCode
	}
	result, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none signedIn, err error) {
		queries := s.queries.WithTx(tx)
		if err := consume(ctx, queries, agentsdb.ConsumeChallengeParams{ID: answer.challengeID}); err != nil {
			return none, err
		}
		agent, err := queries.GetAgent(ctx, *agentID)
		if err != nil {
			return none, err
		}
		return s.signIn(ctx, tx, agent)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, result)
}

// newID returns a random UUID.
func newID() string {
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}
