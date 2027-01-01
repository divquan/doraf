package inventory

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api/internal/identity"
	"github.com/divquan/doraf/apps/api/internal/inventory/inventorydb"
	"github.com/divquan/doraf/apps/api/internal/operations"
	"github.com/divquan/doraf/apps/api/internal/platform/db"
	"github.com/divquan/doraf/apps/api/internal/platform/httpx"
)

const maxTestAgents = 100

// selectAgents replaces the agents who can sell a test batch.
func selectAgents(ctx context.Context, queries *inventorydb.Queries, batchID string, agentIDs []string) error {
	if err := queries.UnselectAgents(ctx, batchID); err != nil {
		return err
	}
	selected, err := queries.SelectAgents(ctx, inventorydb.SelectAgentsParams{BatchID: batchID, AgentIds: agentIDs})
	if err == nil && selected != int64(len(agentIDs)) {
		err = refusal(http.StatusNotFound, "INVENTORY_AGENT_NOT_FOUND", "Agent not found", nil)
	}
	return err
}

// lockForSale locks a batch that an administrator has not taken off sale.
func lockForSale(ctx context.Context, queries *inventorydb.Queries, id string) (inventorydb.LockBatchRow, error) {
	batch, err := queries.LockBatch(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = httpx.NotFound("Inventory batch not found")
	case err == nil && batch.RemovedAt != nil:
		err = httpx.Conflict("This batch is already off sale")
	}
	return batch, err
}

// restrict makes a batch a test batch, or changes who can sell it.
func (s *Service) restrict(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	id, err := httpx.PathID(r, "batchId")
	if err != nil {
		return err
	}
	type restriction struct {
		agentIDs []string
		reason   string
	}
	body, err := httpx.Body(r, func(f *httpx.Fields) restriction {
		return restriction{f.IDs("agentIds", maxTestAgents), identity.Reason(f)}
	})
	if err != nil {
		return err
	}
	ctx := r.Context()
	agents, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none []inventorydb.ListBatchAgentsRow, err error) {
		queries := s.queries.WithTx(tx)
		batch, err := lockForSale(ctx, queries, id)
		if err != nil {
			return none, err
		}
		action := "INVENTORY_TEST_AGENTS_CHANGED"
		if !batch.IsTest {
			action = "INVENTORY_BATCH_MARKED_AS_TEST"
			if err := queries.MarkBatchAsTest(ctx, id); err != nil {
				return none, err
			}
		}
		if err := selectAgents(ctx, queries, id, body.agentIDs); err != nil {
			return none, err
		}
		err = operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
			Action: action, EntityType: "INVENTORY_BATCH", EntityID: id, Reason: body.reason,
			Metadata: map[string]any{"testAgentIds": body.agentIDs},
		})
		if err != nil {
			return none, err
		}
		return queries.ListBatchAgents(ctx, id)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, struct {
		TestAgents []inventorydb.ListBatchAgentsRow `json:"testAgents"`
	}{agents})
}

// remove takes the unsold vouchers of a batch off sale for good. A voucher held
// for a buyer who is paying is sold if they do, and void if they do not.
func (s *Service) remove(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	id, err := httpx.PathID(r, "batchId")
	if err != nil {
		return err
	}
	reason, err := httpx.Body(r, identity.Reason)
	if err != nil {
		return err
	}
	ctx := r.Context()
	voided, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (voided int64, err error) {
		queries := s.queries.WithTx(tx)
		if _, err := lockForSale(ctx, queries, id); err != nil {
			return 0, err
		}
		if err := queries.RemoveBatch(ctx, id); err != nil {
			return 0, err
		}
		voided, err = queries.VoidAvailableVouchers(ctx, inventorydb.VoidAvailableVouchersParams{
			BatchID: id, ActorID: staff.ID,
		})
		if err != nil {
			return 0, err
		}
		return voided, operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
			Action: "INVENTORY_BATCH_REMOVED", EntityType: "INVENTORY_BATCH", EntityID: id, Reason: reason,
			Metadata: map[string]any{"voidedVoucherCount": voided},
		})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, struct {
		Voided int64 `json:"voidedVoucherCount"`
	}{voided})
}
