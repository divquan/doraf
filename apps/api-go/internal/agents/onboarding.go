package agents

import (
	"net/http"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/agents/agentsdb"
	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/pricing"
)

// steps says how far along each action puts an agent.
var steps = map[string]int32{
	"START": 1, "STOREFRONT_CONFIGURED": 1, "PRICES_CONFIGURED": 2, "PRODUCTS_REVIEWED": 3,
	"STOREFRONT_SHARED": 4, "COMPLETE": 4, "DISMISS": 0,
}

type onboardingStep struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Complete    bool   `json:"complete"`
}

type onboardingStore struct {
	URL        string  `json:"url"`
	StoreName  *string `json:"storeName"`
	Slug       *string `json:"slug"`
	WebSalesID string  `json:"webSalesId"`
}

type onboarding struct {
	Status          string               `json:"status"`
	CurrentStep     int32                `json:"currentStep"`
	CompletedCount  int                  `json:"completedCount"`
	TotalSteps      int                  `json:"totalSteps"`
	StartedAt       *time.Time           `json:"startedAt"`
	CompletedAt     *time.Time           `json:"completedAt"`
	LastDismissedAt *time.Time           `json:"lastDismissedAt"`
	Steps           []onboardingStep     `json:"steps"`
	Prices          []pricing.AgentPrice `json:"prices"`
	Storefront      onboardingStore      `json:"storefront"`
}

func (s *Service) onboarding(r *http.Request, agentID string) (onboarding, error) {
	ctx := r.Context()
	// Agents from before onboarding existed have no record of it.
	if err := s.queries.CreateOnboarding(ctx, agentID); err != nil {
		return onboarding{}, err
	}
	progress, err := s.queries.GetOnboarding(ctx, agentID)
	if err != nil {
		return onboarding{}, err
	}
	prices, priced, err := s.prices(ctx, agentID)
	if err != nil {
		return onboarding{}, err
	}
	store, err := s.storefront(ctx, agentID)
	if err != nil {
		return onboarding{}, err
	}
	result := onboarding{
		Status: "NOT_STARTED", CurrentStep: progress.CurrentStep, StartedAt: progress.StartedAt,
		CompletedAt: progress.CompletedAt, LastDismissedAt: progress.LastDismissedAt,
		Steps: []onboardingStep{
			{"store", "Name your store and link", "Give buyers a clear store name and an easy-to-share web link.",
				text(store.StoreName) != "" && text(store.Slug) != ""},
			{"prices", "Set your prices", "Choose what buyers pay and see your profit per checker.", priced},
			{"products", "Review availability", "Check which products are ready to sell today.",
				progress.ProductsReviewedAt != nil},
			{"share", "Share your store link", "Copy your finished link and start reaching buyers.",
				progress.StorefrontSharedAt != nil},
		},
		Prices:     prices,
		Storefront: onboardingStore{store.SubdomainURL, store.StoreName, store.Slug, store.WebSalesID},
	}
	result.TotalSteps = len(result.Steps)
	for _, step := range result.Steps {
		if step.Complete {
			result.CompletedCount++
		}
	}
	if progress.CompletedAt != nil {
		result.Status = "COMPLETED"
	} else if progress.StartedAt != nil {
		result.Status = "IN_PROGRESS"
	}
	return result, nil
}

func (s *Service) showOnboarding(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	progress, err := s.onboarding(r, agent.ID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, progress)
}

func (s *Service) recordOnboarding(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	action, err := httpx.Body(r, func(f *httpx.Fields) string {
		return f.OneOf("action", "START", "STOREFRONT_CONFIGURED", "PRICES_CONFIGURED", "PRODUCTS_REVIEWED",
			"STOREFRONT_SHARED", "COMPLETE", "DISMISS")
	})
	if err != nil {
		return err
	}
	progress, err := s.onboarding(r, agent.ID)
	if err != nil {
		return err
	}
	switch {
	case action == "STOREFRONT_CONFIGURED" && !progress.Steps[0].Complete:
		return httpx.BadRequest("Set your store name and store link before continuing")
	case action == "PRICES_CONFIGURED" && !progress.Steps[1].Complete:
		return httpx.BadRequest("Set a valid price for each product before continuing")
	case action == "COMPLETE" && progress.CompletedCount < progress.TotalSteps:
		return httpx.BadRequest("Complete the setup checklist before finishing onboarding")
	}
	err = s.queries.RecordOnboarding(r.Context(), agentsdb.RecordOnboardingParams{
		AgentID: agent.ID, Step: steps[action], Action: action,
	})
	if err != nil {
		return err
	}
	if progress, err = s.onboarding(r, agent.ID); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, progress)
}
