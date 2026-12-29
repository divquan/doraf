// Package agents owns the people who sell: how they sign up and in, their
// onboarding, and their storefronts.
package agents

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/agents/agentsdb"
	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/hubtel"
	"github.com/divquan/doraf/apps/api-go/internal/pricing"
)

type Service struct {
	pool    *pgxpool.Pool
	queries *agentsdb.Queries
	people  *identity.Service
	pricing *pricing.Service
	sms     *hubtel.Client // nil when SMS is not configured
	logger  *slog.Logger
	config  config.Config
	codes   *httpx.Limiter
}

func New(
	pool *pgxpool.Pool, people *identity.Service, prices *pricing.Service, sms *hubtel.Client,
	logger *slog.Logger, settings config.Config,
) *Service {
	return &Service{pool, agentsdb.New(pool), people, prices, sms, logger, settings, httpx.NewLimiter()}
}

func (s *Service) Routes(router *httpx.Router) {
	const auth = "/v1/agent-auth/"
	router.Handle("POST "+auth+"registration/otp", s.startRegistration)
	router.Handle("POST "+auth+"registration/verify", s.verifyRegistration)
	router.Handle("POST "+auth+"registration/complete", s.completeRegistration)
	router.Handle("POST "+auth+"login/otp", s.startLogin)
	router.Handle("POST "+auth+"login/verify", s.verifyLogin)
	router.Handle("POST "+auth+"withdrawals/otp", s.people.Agent(s.startWithdrawal))
	router.Handle("POST "+auth+"withdrawals/verify", s.people.Agent(s.verifyWithdrawal))
	router.Handle("GET "+auth+"session", s.people.Agent(session))
	router.Handle("POST "+auth+"logout", s.people.Agent(s.signOut))
	router.Handle("GET "+auth+"onboarding", s.people.Agent(s.showOnboarding))
	router.Handle("POST "+auth+"onboarding", s.people.Agent(s.recordOnboarding))
	router.Handle("GET "+auth+"sales-channel", s.people.Agent(s.showStorefront))

	router.Handle("GET /v1/agent/storefront", s.people.Agent(s.showStorefront))
	router.Handle("PATCH /v1/agent/storefront", s.people.Agent(s.updateStorefront))
	router.Handle("GET /v1/sales-channels/web/{identifier}", s.visitStorefront)

	const agent = " /v1/admin/agents/{agentId}"
	router.Handle("GET"+agent, s.people.Staff(s.showAgent, identity.Administrator))
	router.Handle("POST"+agent+"/suspend", s.people.Staff(s.setStatus(identity.Suspended), identity.Administrator))
	router.Handle("POST"+agent+"/restore", s.people.Staff(s.setStatus(identity.Active), identity.Administrator))
}

func session(w http.ResponseWriter, _ *http.Request, agent identity.Agent) error {
	return httpx.JSON(w, http.StatusOK, map[string]identity.Agent{"agent": agent})
}

func (s *Service) signOut(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	if err := s.people.SignOut(r.Context(), agent.SessionID); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

var errNotFound = httpx.NotFound("Agent not found")

func (s *Service) showAgent(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	agentID, err := httpx.PathID(r, "agentId")
	if err != nil {
		return err
	}
	agent, err := s.queries.GetAgentForStaff(r.Context(), agentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	} else if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, agent)
}

func (s *Service) setStatus(status string) func(http.ResponseWriter, *http.Request, identity.Staff) error {
	action, already := "AGENT_RESTORED", "Agent is already active"
	if status == identity.Suspended {
		action, already = "AGENT_SUSPENDED", "Agent is already suspended"
	}
	return func(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
		agentID, err := httpx.PathID(r, "agentId")
		if err != nil {
			return err
		}
		reason, err := httpx.Body(r, identity.Reason)
		if err != nil {
			return err
		}
		ctx := r.Context()
		agent, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none agentsdb.SetAgentStatusRow, err error) {
			queries := s.queries.WithTx(tx)
			previous, err := queries.LockAgent(ctx, agentID)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				return none, errNotFound
			case err != nil:
				return none, err
			case previous == status:
				return none, httpx.Conflict(already)
			}
			agent, err := queries.SetAgentStatus(ctx, agentsdb.SetAgentStatusParams{ID: agentID, Status: status})
			if err != nil {
				return none, err
			}
			return agent, operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
				Action: action, EntityType: "AGENT", EntityID: agentID, Reason: reason,
				Metadata: map[string]string{"previousStatus": previous, "resultingStatus": status},
			})
		})
		if err != nil {
			return err
		}
		return httpx.JSON(w, http.StatusCreated, agent)
	}
}

// prices also reports whether an agent has priced everything they can sell.
func (s *Service) prices(ctx context.Context, agentID string) (prices []pricing.AgentPrice, complete bool, err error) {
	prices, err = s.pricing.ForAgent(ctx, agentID)
	complete = len(prices) > 0
	for _, price := range prices {
		complete = complete && price.Pricing.RetailPriceMinor != nil
	}
	return prices, complete, err
}
