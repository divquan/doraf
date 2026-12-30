// Package pricing owns what agents pay, what they may charge, and what they do
// charge.
package pricing

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/pricing/pricingdb"
)

type Service struct {
	pool    *pgxpool.Pool
	queries *pricingdb.Queries
}

func New(pool *pgxpool.Pool) *Service { return &Service{pool, pricingdb.New(pool)} }

func (s *Service) Routes(router *httpx.Router, people *identity.Service) {
	router.Handle("GET /v1/agent-auth/prices", people.Agent(s.listForAgent))
	router.Handle("POST /v1/agent-auth/prices/{productId}", people.Agent(s.setRetailPrice))

	router.Handle("GET /v1/admin/products/pricing",
		people.Staff(s.listForStaff, identity.Administrator, identity.Support))
	router.Handle("POST /v1/admin/products/{productId}/pricing-policies",
		people.Staff(s.createPolicy, identity.Administrator))
	router.Handle("POST /v1/admin/products/{productId}/agent-overrides/{agentId}",
		people.Staff(s.createOverride, identity.Administrator))
	router.Handle("GET /v1/admin/agents/{agentId}/pricing-overrides",
		people.Staff(s.listOverrides, identity.Administrator))
	router.Handle("POST /v1/admin/agents/{agentId}/pricing-overrides/{overrideId}/close",
		people.Staff(s.closeOverride, identity.Administrator))
}

// AgentPrice is one product as one agent sells it.
type AgentPrice struct {
	Product struct {
		ID              string `json:"id"`
		Code            string `json:"code"`
		Name            string `json:"name"`
		ScopeDisclosure string `json:"scopeDisclosure"`
		Status          string `json:"status"`
	} `json:"product"`
	Pricing struct {
		Currency                string `json:"currency"`
		BasePriceMinor          int64  `json:"basePriceMinor"`
		MaximumRetailPriceMinor int64  `json:"maximumRetailPriceMinor"`
		RetailPriceMinor        *int64 `json:"retailPriceMinor"` // nil until the agent sets it
		ProfitMinor             *int64 `json:"profitMinor"`
		Source                  string `json:"source"`
	} `json:"pricing"`
}

// ForAgent lists what an agent can sell. Products without a usable price range
// are left out.
func (s *Service) ForAgent(ctx context.Context, agentID string) ([]AgentPrice, error) {
	return listPrices(ctx, s.queries, agentID, nil)
}

// ForSale returns one product as an agent sells it now. It is nil when the
// product has no usable price range.
func ForSale(ctx context.Context, tx pgx.Tx, agentID, productID string) (*AgentPrice, error) {
	prices, err := listPrices(ctx, pricingdb.New(tx), agentID, &productID)
	if err != nil || len(prices) == 0 {
		return nil, err
	}
	return &prices[0], nil
}

func listPrices(ctx context.Context, queries *pricingdb.Queries, agentID string, productID *string) ([]AgentPrice, error) {
	rows, err := queries.ListAgentPrices(ctx, pricingdb.ListAgentPricesParams{AgentID: agentID, ProductID: productID})
	if err != nil {
		return nil, err
	}
	var prices []AgentPrice
	for _, row := range rows {
		if row.MaximumRetailPriceMinor < row.BasePriceMinor {
			continue
		}
		var price AgentPrice
		price.Product.ID = row.ID
		price.Product.Code = row.Code
		price.Product.Name = row.Name
		price.Product.ScopeDisclosure = row.ScopeDisclosure
		price.Product.Status = row.Status
		price.Pricing.Currency = row.Currency
		price.Pricing.BasePriceMinor = row.BasePriceMinor
		price.Pricing.MaximumRetailPriceMinor = row.MaximumRetailPriceMinor
		price.Pricing.Source = "DEFAULT"
		if row.IsOverride {
			price.Pricing.Source = "AGENT_OVERRIDE"
		}
		if row.RetailPriceMinor != nil {
			profit := *row.RetailPriceMinor - row.BasePriceMinor
			price.Pricing.RetailPriceMinor, price.Pricing.ProfitMinor = row.RetailPriceMinor, &profit
		}
		prices = append(prices, price)
	}
	return prices, nil
}

func (s *Service) listForAgent(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	prices, err := s.ForAgent(r.Context(), agent.ID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, prices)
}

type priceSet struct {
	Price    pricingdb.AgentProductPrice `json:"price"`
	Replayed bool                        `json:"replayed"`
}

func (s *Service) setRetailPrice(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	productID, err := httpx.PathID(r, "productId")
	if err != nil {
		return err
	}
	retailPrice, err := httpx.Body(r, func(f *httpx.Fields) int64 { return f.Whole("retailPriceMinor") })
	if err != nil {
		return err
	}
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	if agent.Status != identity.Active {
		return httpx.Forbidden("Suspended agents cannot change retail prices")
	}
	request := operations.Request{
		Scope: "agent:" + agent.ID + ":retail-price:" + productID, Key: key,
		Operation: "SET_AGENT_RETAIL_PRICE", Content: retailPrice,
	}
	ctx := r.Context()
	set, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none priceSet, err error) {
		queries := s.queries.WithTx(tx)
		if earlier, err := operations.Once(ctx, tx, request); err != nil {
			return none, err
		} else if earlier != "" {
			price, err := queries.GetAgentPrice(ctx, earlier)
			return priceSet{price, true}, err
		}
		if err := queries.LockProductForAgentPrice(ctx, productID); err != nil {
			return none, err
		}
		allowed, err := queries.ListAgentPrices(ctx, pricingdb.ListAgentPricesParams{
			AgentID: agent.ID, ProductID: &productID,
		})
		if err != nil {
			return none, err
		}
		if len(allowed) == 0 {
			return none, httpx.NotFound("No active pricing policy exists for this product")
		}
		if retailPrice < allowed[0].BasePriceMinor || retailPrice > allowed[0].MaximumRetailPriceMinor {
			return none, httpx.BadRequest("Retail price is outside the permitted range")
		}
		price, err := queries.SetAgentPrice(ctx, pricingdb.SetAgentPriceParams{
			AgentID: agent.ID, ProductID: productID, RetailPriceMinor: retailPrice,
		})
		if err != nil {
			return none, err
		}
		if err := operations.Enqueue(ctx, tx, priceEvent("AGENT_RETAIL_PRICE_SET", price)); err != nil {
			return none, err
		}
		return priceSet{price, false}, operations.Done(ctx, tx, request, price.ID)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, set)
}

func priceEvent(name string, price pricingdb.AgentProductPrice) operations.OutboxEvent {
	return operations.OutboxEvent{
		Type: name, AggregateType: "AGENT_PRODUCT_PRICE", AggregateID: price.ID, Version: price.Version,
		Payload: map[string]string{"agentId": price.AgentID, "productId": price.ProductID},
	}
}

type productPolicy struct {
	pricingdb.ListProductsRow
	Policy *pricingdb.ProductPricingPolicy `json:"policy"`
}

func (s *Service) productPolicies(ctx context.Context) ([]productPolicy, error) {
	products, err := s.queries.ListProducts(ctx)
	if err != nil {
		return nil, err
	}
	policies, err := s.queries.ListCurrentPolicies(ctx)
	if err != nil {
		return nil, err
	}
	current := map[string]*pricingdb.ProductPricingPolicy{}
	for index := range policies {
		current[policies[index].ProductID] = &policies[index]
	}
	var result []productPolicy
	for _, product := range products {
		result = append(result, productPolicy{product, current[product.ID]})
	}
	return result, nil
}

func (s *Service) listForStaff(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	products, err := s.productPolicies(r.Context())
	if err != nil {
		return err
	}
	agents, err := s.queries.ListAgents(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, struct {
		Products   []productPolicy           `json:"products"`
		Agents     []pricingdb.ListAgentsRow `json:"agents"`
		ViewerRole string                    `json:"viewerRole"`
	}{products, agents, staff.Role})
}

func (s *Service) listOverrides(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	agentID, err := httpx.PathID(r, "agentId")
	if err != nil {
		return err
	}
	overrides, err := s.queries.ListOverrides(r.Context(), agentID)
	if err != nil {
		return err
	}
	products, err := s.productPolicies(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, struct {
		Overrides []pricingdb.ListOverridesRow `json:"overrides"`
		Products  []productPolicy              `json:"products"`
	}{overrides, products})
}

var errRange = httpx.BadRequest("Maximum retail price must be at least the base price")

var errOverlap = httpx.Conflict("Another price change already starts at or after that time")

type newPolicy struct {
	ProductID     string    `json:"productId"`
	BasePrice     int64     `json:"basePriceMinor"`
	MaximumPrice  int64     `json:"maximumRetailPriceMinor"`
	EffectiveFrom time.Time `json:"effectiveFrom"`
	Reason        string    `json:"reason"`
}

type policyCreated struct {
	Policy   pricingdb.ProductPricingPolicy `json:"policy"`
	Clamped  int                            `json:"clampedPriceCount"`
	Replayed bool                           `json:"replayed"`
}

func (s *Service) createPolicy(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	productID, err := httpx.PathID(r, "productId")
	if err != nil {
		return err
	}
	body, err := httpx.Body(r, func(f *httpx.Fields) newPolicy {
		return newPolicy{
			productID, f.Whole("basePriceMinor"), f.Whole("maximumRetailPriceMinor"),
			f.Time("effectiveFrom"), identity.Reason(f),
		}
	})
	if err != nil {
		return err
	}
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	if body.MaximumPrice < body.BasePrice {
		return errRange
	}
	request := operations.Request{
		Scope: "internal:" + staff.ID + ":pricing-policy:" + productID, Key: key,
		Operation: "CREATE_PRODUCT_PRICING_POLICY", Content: body,
	}
	ctx := r.Context()
	created, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none policyCreated, err error) {
		queries := s.queries.WithTx(tx)
		if earlier, err := operations.Once(ctx, tx, request); err != nil {
			return none, err
		} else if earlier != "" {
			policy, err := queries.GetPolicy(ctx, earlier)
			return policyCreated{Policy: policy, Replayed: true}, err
		}
		_, err = queries.LockProductForPricing(ctx, productID)
		if errors.Is(err, pgx.ErrNoRows) {
			return none, httpx.NotFound("Product not found")
		} else if err != nil {
			return none, err
		}
		err = queries.EndPolicyAt(ctx, pricingdb.EndPolicyAtParams{ProductID: productID, Moment: body.EffectiveFrom})
		if err != nil {
			return none, err
		}
		row, err := queries.CreatePolicy(ctx, pricingdb.CreatePolicyParams{
			ProductID: productID, BasePriceMinor: body.BasePrice, MaximumRetailPriceMinor: body.MaximumPrice,
			EffectiveFrom: body.EffectiveFrom, Reason: body.Reason,
		})
		if err != nil {
			return none, err
		}
		policy := row.ProductPricingPolicy
		err = operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
			Action: "PRODUCT_PRICING_POLICY_CREATED", EntityType: "PRODUCT_PRICING_POLICY",
			EntityID: policy.ID, Reason: body.Reason,
			Metadata: map[string]any{
				"productId": productID, "basePriceMinor": body.BasePrice,
				"maximumRetailPriceMinor": body.MaximumPrice,
			},
		})
		if err != nil {
			return none, err
		}
		clamped, err := s.announce(ctx, tx, staff, announcement{
			aggregate: "PRODUCT_PRICING_POLICY", id: policy.ID, reason: body.Reason, productID: productID,
			startsAt: policy.EffectiveFrom, isScheduled: row.IsScheduled,
			details: map[string]string{"policyId": policy.ID},
		})
		if err != nil {
			return none, err
		}
		return policyCreated{policy, clamped, false}, operations.Done(ctx, tx, request, policy.ID)
	})
	if db.Violates(err, "product_pricing_policy_no_overlap") {
		return errOverlap
	} else if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, created)
}

type newOverride struct {
	ProductID     string    `json:"productId"`
	AgentID       string    `json:"agentId"`
	BasePrice     *int64    `json:"basePriceMinor"`
	MaximumPrice  *int64    `json:"maximumRetailPriceMinor"`
	EffectiveFrom time.Time `json:"effectiveFrom"`
	Reason        string    `json:"reason"`
}

type overrideCreated struct {
	Override pricingdb.AgentPricingOverride `json:"override"`
	Clamped  int                            `json:"clampedPriceCount"`
	Replayed bool                           `json:"replayed"`
}

func (s *Service) createOverride(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	productID, err := httpx.PathID(r, "productId")
	if err != nil {
		return err
	}
	agentID, err := httpx.PathID(r, "agentId")
	if err != nil {
		return err
	}
	body, err := httpx.Body(r, func(f *httpx.Fields) newOverride {
		return newOverride{
			productID, agentID, f.OptionalWhole("basePriceMinor"), f.OptionalWhole("maximumRetailPriceMinor"),
			f.Time("effectiveFrom"), identity.Reason(f),
		}
	})
	if err != nil {
		return err
	}
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	if body.BasePrice == nil && body.MaximumPrice == nil {
		return httpx.BadRequest("At least one override value is required")
	}
	if body.BasePrice != nil && body.MaximumPrice != nil && *body.MaximumPrice < *body.BasePrice {
		return errRange
	}
	request := operations.Request{
		Scope: "internal:" + staff.ID + ":agent-pricing-override:" + productID + ":" + agentID, Key: key,
		Operation: "CREATE_AGENT_PRICING_OVERRIDE", Content: body,
	}
	ctx := r.Context()
	created, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none overrideCreated, err error) {
		queries := s.queries.WithTx(tx)
		if earlier, err := operations.Once(ctx, tx, request); err != nil {
			return none, err
		} else if earlier != "" {
			override, err := queries.GetOverride(ctx, earlier)
			return overrideCreated{Override: override, Replayed: true}, err
		}
		_, err = queries.LockProductForPricing(ctx, productID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return none, err
		}
		if agentExists, existsErr := queries.AgentExists(ctx, agentID); existsErr != nil {
			return none, existsErr
		} else if err != nil || !agentExists {
			return none, httpx.NotFound("Agent or product not found")
		}
		if err := checkOverride(ctx, queries, body); err != nil {
			return none, err
		}
		err = queries.EndOverrideAt(ctx, pricingdb.EndOverrideAtParams{
			AgentID: agentID, ProductID: productID, Moment: body.EffectiveFrom,
		})
		if err != nil {
			return none, err
		}
		row, err := queries.CreateOverride(ctx, pricingdb.CreateOverrideParams{
			AgentID: agentID, ProductID: productID, BasePriceMinor: body.BasePrice,
			MaximumRetailPriceMinor: body.MaximumPrice, EffectiveFrom: body.EffectiveFrom, Reason: body.Reason,
		})
		if err != nil {
			return none, err
		}
		override := row.AgentPricingOverride
		where := map[string]string{"agentId": agentID, "productId": productID}
		err = operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
			Action: "AGENT_PRICING_OVERRIDE_CREATED", EntityType: "AGENT_PRICING_OVERRIDE",
			EntityID: override.ID, Reason: body.Reason, Metadata: where,
		})
		if err != nil {
			return none, err
		}
		clamped, err := s.announce(ctx, tx, staff, announcement{
			aggregate: "AGENT_PRICING_OVERRIDE", id: override.ID, reason: body.Reason,
			productID: productID, agentID: &agentID,
			startsAt: override.EffectiveFrom, isScheduled: row.IsScheduled,
			details: where,
		})
		if err != nil {
			return none, err
		}
		return overrideCreated{override, clamped, false}, operations.Done(ctx, tx, request, override.ID)
	})
	if db.Violates(err, "agent_pricing_override_no_overlap") {
		return errOverlap
	} else if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, created)
}

// checkOverride checks an override together with the policy it will change.
func checkOverride(ctx context.Context, queries *pricingdb.Queries, override newOverride) error {
	policy, err := queries.GetPolicyAt(ctx, pricingdb.GetPolicyAtParams{
		ProductID: override.ProductID, Moment: override.EffectiveFrom,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.BadRequest("No default pricing policy exists at the override start time")
	} else if err != nil {
		return err
	}
	base, maximum := policy.BasePriceMinor, policy.MaximumRetailPriceMinor
	if override.BasePrice != nil {
		base = *override.BasePrice
	}
	if override.MaximumPrice != nil {
		maximum = *override.MaximumPrice
	}
	if maximum < base {
		return httpx.BadRequest("The effective maximum retail price must be at least the effective base price")
	}
	return nil
}

func (s *Service) closeOverride(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	agentID, err := httpx.PathID(r, "agentId")
	if err != nil {
		return err
	}
	overrideID, err := httpx.PathID(r, "overrideId")
	if err != nil {
		return err
	}
	reason, err := httpx.Body(r, identity.Reason)
	if err != nil {
		return err
	}
	type closed struct {
		Override pricingdb.AgentPricingOverride `json:"override"`
		Clamped  int                            `json:"clampedPriceCount"`
	}
	ctx := r.Context()
	result, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none closed, err error) {
		queries := s.queries.WithTx(tx)
		override, err := queries.GetOverride(ctx, overrideID)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && override.AgentID != agentID {
			return none, httpx.NotFound("Pricing override not found")
		} else if err != nil {
			return none, err
		}
		if _, err := queries.LockProductForPricing(ctx, override.ProductID); err != nil {
			return none, err
		}
		override, err = queries.CloseOverride(ctx, overrideID)
		if errors.Is(err, pgx.ErrNoRows) {
			return none, httpx.Conflict("Pricing override is already inactive")
		} else if err != nil {
			return none, err
		}
		const name = "AGENT_PRICING_OVERRIDE_CLOSED"
		where := map[string]string{"agentId": agentID, "productId": override.ProductID}
		err = operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
			Action: name, EntityType: "AGENT_PRICING_OVERRIDE", EntityID: overrideID,
			Reason: reason, Metadata: where,
		})
		if err != nil {
			return none, err
		}
		err = operations.Enqueue(ctx, tx, operations.OutboxEvent{
			Type: name, AggregateType: "AGENT_PRICING_OVERRIDE", AggregateID: overrideID, Version: 1,
			Payload: where,
		})
		if err != nil {
			return none, err
		}
		clamped, err := s.clamp(ctx, tx, staff.Actor, override.ProductID, &agentID, reason)
		return closed{override, clamped}, err
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, result)
}

type announcement struct {
	aggregate, id, reason string
	productID             string
	agentID               *string
	startsAt              time.Time
	isScheduled           bool
	details               map[string]string
}

// announce queues the events of a new policy or override. One that is already
// in force also corrects the prices it no longer allows.
func (s *Service) announce(ctx context.Context, tx pgx.Tx, staff identity.Staff, change announcement) (clamped int, err error) {
	event := operations.OutboxEvent{
		Type: change.aggregate + "_CREATED", AggregateType: change.aggregate, AggregateID: change.id,
		Version: 1, Payload: change.details,
	}
	if err := operations.Enqueue(ctx, tx, event); err != nil {
		return 0, err
	}
	if !change.isScheduled {
		return s.clamp(ctx, tx, staff.Actor, change.productID, change.agentID, change.reason)
	}
	event.Type, event.AvailableAt = change.aggregate+"_ACTIVATION_DUE", &change.startsAt
	return 0, operations.Enqueue(ctx, tx, event)
}

// clamp moves agents' prices to the nearest one still allowed. The product must
// be locked.
func (s *Service) clamp(ctx context.Context, tx pgx.Tx, actor operations.Actor, productID string, agentID *string, reason string) (int, error) {
	queries := s.queries.WithTx(tx)
	prices, err := queries.ListPricesOutOfRange(ctx, pricingdb.ListPricesOutOfRangeParams{
		ProductID: productID, AgentID: agentID,
	})
	if err != nil {
		return 0, err
	}
	for _, price := range prices {
		if price.MaximumRetailPriceMinor < price.BasePriceMinor {
			return 0, httpx.BadRequest("Effective pricing policy is invalid")
		}
		allowed := min(max(price.RetailPriceMinor, price.BasePriceMinor), price.MaximumRetailPriceMinor)
		updated, err := queries.ClampPrice(ctx, pricingdb.ClampPriceParams{ID: price.ID, RetailPriceMinor: allowed})
		if err != nil {
			return 0, err
		}
		err = operations.Audit(ctx, tx, actor, operations.AuditEvent{
			Action: "AGENT_RETAIL_PRICE_CLAMPED", EntityType: "AGENT_PRODUCT_PRICE", EntityID: price.ID,
			Reason: reason,
			Metadata: map[string]int64{
				"previousRetailPriceMinor": price.RetailPriceMinor, "resultingRetailPriceMinor": allowed,
				"effectiveBasePriceMinor":          price.BasePriceMinor,
				"effectiveMaximumRetailPriceMinor": price.MaximumRetailPriceMinor,
			},
		})
		if err != nil {
			return 0, err
		}
		if err := operations.Enqueue(ctx, tx, priceEvent("AGENT_RETAIL_PRICE_CLAMPED", updated)); err != nil {
			return 0, err
		}
	}
	return len(prices), nil
}
