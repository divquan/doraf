package pricing

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
)

// PolicyStarted corrects agents' prices when a policy that was set in advance
// comes into force. By then another change may have replaced it.
func (s *Service) PolicyStarted(ctx context.Context, event operations.Event) error {
	policy, err := s.queries.GetPolicy(ctx, event.AggregateID)
	if err != nil {
		return err
	}
	return s.applyScheduled(ctx, event, policy.ProductID, nil, policy.Reason, func(tx pgx.Tx) (bool, error) {
		current, err := s.queries.WithTx(tx).CurrentPolicyID(ctx, policy.ProductID)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return current == policy.ID, err
	})
}

// OverrideStarted does the same for one agent.
func (s *Service) OverrideStarted(ctx context.Context, event operations.Event) error {
	override, err := s.queries.GetOverride(ctx, event.AggregateID)
	if err != nil {
		return err
	}
	return s.applyScheduled(ctx, event, override.ProductID, &override.AgentID, override.Reason,
		func(tx pgx.Tx) (bool, error) { return s.queries.WithTx(tx).IsOverrideInForce(ctx, override.ID) })
}

func (s *Service) applyScheduled(
	ctx context.Context, event operations.Event, productID string, agentID *string, reason string,
	inForce func(pgx.Tx) (bool, error),
) error {
	_, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		if _, err := s.queries.WithTx(tx).LockProductForPricing(ctx, productID); err != nil {
			return none, err
		}
		if applies, err := inForce(tx); err != nil || !applies {
			return none, err
		}
		// The audit trail names whoever set the price.
		actor, requestID, err := operations.FindAudit(ctx, tx, event.AggregateType+"_CREATED", event.AggregateID)
		if err != nil {
			return none, err
		}
		why := []rune("Scheduled activation: " + reason)
		_, err = s.clamp(httpx.WithRequestID(ctx, requestID), tx, actor, productID, agentID,
			string(why[:min(len(why), 500)]))
		return none, err
	})
	return err
}
