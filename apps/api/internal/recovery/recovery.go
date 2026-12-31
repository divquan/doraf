// Package recovery shows buyers the vouchers of an earlier order again, once
// they prove that they have the phone the vouchers were sent to.
package recovery

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api/internal/contacts"
	"github.com/divquan/doraf/apps/api/internal/inventory"
	"github.com/divquan/doraf/apps/api/internal/platform/config"
	"github.com/divquan/doraf/apps/api/internal/platform/db"
	"github.com/divquan/doraf/apps/api/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api/internal/platform/hubtel"
	"github.com/divquan/doraf/apps/api/internal/platform/seal"
	"github.com/divquan/doraf/apps/api/internal/recovery/recoverydb"
)

// accessTime is how long the vouchers stay visible after the right code.
const accessTime = 10 * time.Minute

// codesPerOrder stops anyone who knows an order's reference from flooding its
// phone from many addresses.
var codesPerOrder = httpx.Limit{Count: 10, Every: time.Hour}

type Service struct {
	pool     *pgxpool.Pool
	queries  *recoverydb.Queries
	vouchers *inventory.Service
	sms      *hubtel.Client // nil when SMS is not configured
	logger   *slog.Logger
	settings config.Config
	codes    *httpx.Limiter
}

func New(
	pool *pgxpool.Pool, vouchers *inventory.Service, sms *hubtel.Client, logger *slog.Logger, settings config.Config,
) *Service {
	return &Service{pool, recoverydb.New(pool), vouchers, sms, logger, settings, httpx.NewLimiter()}
}

func (s *Service) Routes(router *httpx.Router) {
	router.Handle("POST /v1/buyer-recovery/request", s.request)
	router.Handle("POST /v1/buyer-recovery/verify", s.verify)
	router.Handle("GET /v1/buyer-recovery/vouchers", s.reveal)
}

var orderReference = regexp.MustCompile(`(?i)^DRF-[a-f0-9]{24}$`)

func readReference(f *httpx.Fields) string {
	reference := f.Text("orderReference", httpx.Check(
		"must match /^DRF-[a-f0-9]{24}$/i regular expression", orderReference.MatchString))
	return strings.Replace(strings.ToLower(reference), "drf-", "DRF-", 1)
}

// request sends a code to the phone of an order. The answer never says whether
// the order exists.
func (s *Service) request(w http.ResponseWriter, r *http.Request) error {
	reference, err := httpx.Body(r, readReference)
	if err != nil {
		return err
	}
	if err := s.codes.Allow("recovery", reference, codesPerOrder); err != nil {
		return err
	}
	if s.sms == nil && s.settings.Production {
		return httpx.Unavailable("SMS delivery is not configured", nil)
	}
	ctx := r.Context()
	challengeID, expiresAt := uuid.NewV4().String(), time.Now().Add(s.settings.Agents.OTPTTL)
	order, err := s.queries.FindOrder(ctx, reference)
	if err == nil {
		err = s.sendCode(ctx, order, challengeID, expiresAt)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, struct {
		Accepted    bool      `json:"accepted"`
		ChallengeID string    `json:"challengeId"`
		ExpiresAt   time.Time `json:"expiresAt"`
	}{true, challengeID, expiresAt})
}

// sendCode replaces any earlier code for the order.
func (s *Service) sendCode(ctx context.Context, order recoverydb.FindOrderRow, challengeID string, expiresAt time.Time) error {
	phone, err := contacts.Read(s.settings.Keys, contacts.DeliveryPhone, order.DeliveryPhoneCiphertext)
	if err != nil {
		return fmt.Errorf("read the phone number of order %s: %w", order.ID, err)
	}
	code := seal.Code()
	_, err = db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		batch := db.NewBatch(tx)
		queries := recoverydb.New(batch)
		return none, errors.Join(
			queries.CancelChallenges(ctx, order.ID),
			queries.CreateChallenge(ctx, recoverydb.CreateChallengeParams{
				ID: challengeID, OrderID: order.ID, VerifierFingerprint: s.codeFingerprint(challengeID, code),
				MaxAttempts: int32(s.settings.Agents.OTPMaxAttempts), ExpiresAt: expiresAt,
			}),
			record(ctx, queries, challengeID, order.ID, "RECOVERY_REQUESTED", map[string]any{"matchedOrder": true}),
			batch.Send(ctx),
		)
	})
	if err != nil {
		return err
	}
	if s.sms == nil {
		s.logger.Info("development verification code", "challenge", challengeID, "code", code)
		return nil
	}
	answer, err := s.sms.SendCode(ctx, phone, code, s.settings.Agents.OTPTTL)
	if err != nil {
		// Telling the caller would also tell them that the order exists.
		s.logger.Error("recovery code not sent", "challenge", challengeID, "error", err.Error())
		return nil
	}
	s.logger.Info("recovery code sent", "challenge", challengeID, "hubtel", answer)
	return nil
}

func record(ctx context.Context, queries *recoverydb.Queries, challengeID, orderID, event string, metadata map[string]any) error {
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	return queries.RecordEvent(ctx, recoverydb.RecordEventParams{
		ChallengeID: challengeID, OrderID: orderID, EventType: event, SafeMetadata: encoded,
	})
}

func (s *Service) codeFingerprint(challengeID, code string) []byte {
	return seal.Fingerprint(s.settings.Keys.OTPFingerprint, "dashchecker:buyer-recovery-code:v1", challengeID+"\x00"+code)
}

func (s *Service) tokenFingerprint(token string) []byte {
	return seal.Fingerprint(s.settings.Keys.OTPFingerprint, "dashchecker:buyer-recovery-session:v1", token)
}

type answer struct{ challengeID, code string }

var sixDigits = regexp.MustCompile(`^\d{6}$`)

func readAnswer(f *httpx.Fields) answer {
	return answer{f.ID("challengeId"), f.Text("code", httpx.Matches(sixDigits))}
}

var errCode = httpx.Unauthorized("The verification code is invalid")

// verify trades the right code for a token that shows the vouchers.
func (s *Service) verify(w http.ResponseWriter, r *http.Request) error {
	given, err := httpx.Body(r, readAnswer)
	if err != nil {
		return err
	}
	ctx := r.Context()
	challenge, err := s.queries.TryChallenge(ctx, given.challengeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errCode
	} else if err != nil {
		return err
	}
	if !seal.Equal(challenge.VerifierFingerprint, s.codeFingerprint(given.challengeID, given.code)) {
		return errCode
	}
	token, expiresAt := seal.Token(), time.Now().Add(accessTime)
	_, err = db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		queries := s.queries.WithTx(tx)
		consumed, err := queries.ConsumeChallenge(ctx, recoverydb.ConsumeChallengeParams{
			ID: given.challengeID, RecoveryTokenFingerprint: s.tokenFingerprint(token), RecoveryExpiresAt: &expiresAt,
		})
		if err == nil && consumed != 1 {
			err = errCode
		}
		if err != nil {
			return none, err
		}
		return none, record(ctx, queries, given.challengeID, challenge.OrderID, "RECOVERY_VERIFIED", map[string]any{})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"recoveryToken": token, "expiresAt": expiresAt})
}

type product struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type voucher struct {
	Position     int32  `json:"position"`
	SerialNumber string `json:"serialNumber"`
	PIN          string `json:"pin"`
}

func (s *Service) reveal(w http.ResponseWriter, r *http.Request) error {
	token, isBearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !isBearer || token == "" {
		return httpx.Unauthorized("Recovery access is required")
	}
	ctx := r.Context()
	order, err := s.queries.FindRecovery(ctx, s.tokenFingerprint(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Unauthorized("Recovery access has expired")
	} else if err != nil {
		return err
	}
	sold, err := s.vouchers.ForOrder(ctx, order.OrderID)
	if err != nil {
		return err
	}
	if len(sold) != int(order.Quantity) {
		return httpx.Unauthorized("Order is not recoverable")
	}
	vouchers := make([]voucher, len(sold))
	for index, item := range sold {
		vouchers[index] = voucher{item.Position, item.SerialNumber, item.PIN}
	}
	// Recorded before anything is shown, so no access goes unnoticed.
	_, err = db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		queries := s.queries.WithTx(tx)
		return none, errors.Join(
			queries.MarkRecovered(ctx, order.ID),
			record(ctx, queries, order.ID, order.OrderID, "VOUCHERS_REVEALED", map[string]any{"voucherCount": len(sold)}),
		)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, struct {
		OrderReference string    `json:"orderReference"`
		Product        product   `json:"product"`
		Vouchers       []voucher `json:"vouchers"`
		UsageReminder  string    `json:"usageReminder"`
	}{
		order.PublicReference, product{order.Code, order.Name}, vouchers,
		"Each checker supports three checks and locks to one candidate and examination year after first use.",
	})
}
