// Package identity decides who is calling: sessions for agents and staff, and
// passkeys for staff.
package identity

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/identity/identitydb"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

const (
	Administrator = "ADMINISTRATOR"
	Support       = "SUPPORT"

	Active    = "ACTIVE"
	Suspended = "SUSPENDED"
)

type Service struct {
	pool     *pgxpool.Pool
	queries  *identitydb.Queries
	keys     config.Keys
	settings config.Internal
}

func New(pool *pgxpool.Pool, keys config.Keys, settings config.Internal) *Service {
	return &Service{pool, identitydb.New(pool), keys, settings}
}

// Staff is a signed-in administrator or support person.
type Staff struct {
	operations.Actor
	Name      string
	SessionID string
}

// Agent is a signed-in agent. A suspended one can still read.
type Agent struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenantId"`
	Name      string `json:"name"`
	PhoneMask string `json:"phoneMask"`
	Status    string `json:"status"`
	SessionID string `json:"-"`
}

// Staff lets a handler run only for signed-in staff who have one of the roles.
func (s *Service) Staff(handler func(http.ResponseWriter, *http.Request, Staff) error, roles ...string) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		row, err := findSession(r, s.keys, s.queries.GetStaffSession)
		if err != nil {
			return err
		}
		if !slices.Contains(roles, row.Role) {
			return httpx.Forbidden("Insufficient role")
		}
		return handler(w, r, Staff{
			Actor:     operations.Actor{ID: row.ID, Role: row.Role, Strength: row.AuthenticationStrength},
			Name:      row.DisplayName,
			SessionID: row.SessionID,
		})
	}
}

// Agent lets a handler run only for a signed-in agent.
func (s *Service) Agent(handler func(http.ResponseWriter, *http.Request, Agent) error) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		row, err := findSession(r, s.keys, s.queries.GetAgentSession)
		if err != nil {
			return err
		}
		return handler(w, r, Agent{
			ID: row.ID, TenantID: row.TenantID, Name: row.Name, PhoneMask: row.PhoneMask,
			Status: row.Status, SessionID: row.SessionID,
		})
	}
}

var bearerToken = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func findSession[Row any](r *http.Request, keys config.Keys, find func(context.Context, []byte) (Row, error)) (Row, error) {
	var none Row
	required := httpx.Unauthorized("Authentication required")
	token, isBearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !isBearer || !bearerToken.MatchString(token) {
		return none, required
	}
	row, err := find(r.Context(), sessionFingerprint(keys, token))
	if errors.Is(err, pgx.ErrNoRows) {
		return none, required
	}
	return row, err
}

func sessionFingerprint(keys config.Keys, token string) []byte {
	return seal.Fingerprint(keys.SessionFingerprint, "dashchecker:session:v1", token)
}

// SignInAgent starts a session as part of tx and returns its token.
func (s *Service) SignInAgent(ctx context.Context, tx pgx.Tx, agentID string, expiresAt time.Time) (string, error) {
	token := seal.Token()
	return token, s.queries.WithTx(tx).CreateSession(ctx, identitydb.CreateSessionParams{
		AgentID:                &agentID,
		TokenFingerprint:       sessionFingerprint(s.keys, token),
		AuthenticationStrength: "OTP",
		ExpiresAt:              expiresAt,
	})
}

// SignOut ends one session.
func (s *Service) SignOut(ctx context.Context, sessionID string) error {
	return s.queries.RevokeSession(ctx, sessionID)
}
