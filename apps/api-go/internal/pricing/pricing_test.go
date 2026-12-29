package pricing

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/catalog"
	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/platform/dbtest"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/pricing/pricingdb"
)

// An agent who saves a price while staff change the range must be checked
// against the new range, not the one from before the wait.
func TestAgentPriceWaitsForAPolicyChange(t *testing.T) {
	pool, ctx := dbtest.Migrated(t), t.Context()
	if err := catalog.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var productID, agentID string
	err := pool.QueryRow(ctx, `SELECT id FROM product WHERE code = 'BECE'`).Scan(&productID)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx, `WITH tenant AS (INSERT INTO agent_tenant DEFAULT VALUES RETURNING id)
		INSERT INTO agent (tenant_id, name, phone_ciphertext, phone_fingerprint, phone_mask, encryption_key_id, updated_at)
		SELECT id, 'Ama', '\x01', decode(repeat('01', 32), 'hex'), '4567', 'key', now() FROM tenant
		RETURNING id`).Scan(&agentID)
	if err != nil {
		t.Fatal(err)
	}
	service := New(pool)
	policy := pricingdb.CreatePolicyParams{
		ProductID: productID, BasePriceMinor: 1000, MaximumRetailPriceMinor: 1100,
		EffectiveFrom: time.Now().Add(-time.Hour), Reason: "First",
	}
	if _, err := service.queries.CreatePolicy(ctx, policy); err != nil {
		t.Fatal(err)
	}

	change, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer change.Rollback(ctx) //nolint:errcheck // Does nothing after the commit.
	queries := service.queries.WithTx(change)
	if _, err := queries.LockProductForPricing(ctx, productID); err != nil {
		t.Fatal(err)
	}

	saved := make(chan error, 1)
	go func() {
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{"retailPriceMinor":1050}`))
		r.SetPathValue("productId", productID)
		r.Header.Set("Idempotency-Key", "a-price-change")
		saved <- service.setRetailPrice(httptest.NewRecorder(), r, identity.Agent{ID: agentID, Status: identity.Active})
	}()
	for waiting := false; !waiting; time.Sleep(5 * time.Millisecond) {
		select {
		case err := <-saved:
			t.Fatalf("the price did not wait for the policy change: %v", err)
		default:
		}
		err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
	}

	// The change starts after the waiting request did.
	policy.BasePriceMinor, policy.MaximumRetailPriceMinor, policy.EffectiveFrom = 2000, 2100, time.Now()
	err = queries.EndPolicyAt(ctx, pricingdb.EndPolicyAtParams{ProductID: productID, Moment: policy.EffectiveFrom})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queries.CreatePolicy(ctx, policy); err != nil {
		t.Fatal(err)
	}
	if err := change.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if known, ok := (<-saved).(*httpx.Error); !ok || known.Status != http.StatusBadRequest {
		t.Errorf("a price outside the new range was saved: %v", known)
	}
}
