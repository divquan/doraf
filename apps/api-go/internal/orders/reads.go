package orders

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/orders/ordersdb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
)

func (s *Service) staffRoutes(router *httpx.Router, people *identity.Service) {
	router.Handle("GET /v1/agent-auth/orders",
		people.Agent(func(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
			return s.list(w, r, &agent.ID)
		}))
	router.Handle("GET /v1/agent-auth/sales-summary",
		people.Agent(func(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
			return s.summarize(w, r, agent.ID, agentWindow)
		}))
	router.Handle("GET /v1/admin/orders",
		people.Staff(func(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
			return s.list(w, r, nil)
		}, identity.Administrator, identity.Support))
	router.Handle("GET /v1/admin/agents/{agentId}/orders",
		people.Staff(func(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
			agentID, err := httpx.PathID(r, "agentId")
			if err != nil {
				return err
			}
			return s.list(w, r, &agentID)
		}, identity.Administrator))
	router.Handle("GET /v1/admin/agents/{agentId}/summary",
		people.Staff(func(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
			agentID, err := httpx.PathID(r, "agentId")
			if err != nil {
				return err
			}
			return s.summarize(w, r, agentID, staffWindow)
		}, identity.Administrator))
}

type order struct {
	ID                string            `json:"id"`
	PublicReference   string            `json:"publicReference"`
	ProductName       string            `json:"productName"`
	Quantity          int32             `json:"quantity"`
	RetailTotal       string            `json:"retailTotalMinor"`
	AgentProfitTotal  string            `json:"agentProfitTotalMinor"`
	DeliveryPhoneMask string            `json:"deliveryPhoneMask"`
	PaymentState      string            `json:"paymentState"`
	FulfillmentState  string            `json:"fulfillmentState"`
	DeliveryStatus    string            `json:"deliveryStatus"`
	DeliveryChannels  []channelDelivery `json:"deliveryChannels"`
	AgentName         string            `json:"agentName"`
	CreatedAt         time.Time         `json:"createdAt"`
}

type channelDelivery struct {
	Channel string `json:"channel"`
	Status  string `json:"status"`
}

// list answers with one page of an agent's orders, or everyone's.
func (s *Service) list(w http.ResponseWriter, r *http.Request, agentID *string) error {
	total, err := s.queries.CountOrders(r.Context(), agentID)
	if err != nil {
		return err
	}
	page := httpx.PageOf(r, total)
	rows, err := s.queries.ListOrders(r.Context(), ordersdb.ListOrdersParams{
		AgentID: agentID, Size: int32(page.Limit), Skip: page.Skip(),
	})
	if err != nil {
		return err
	}
	var items []order
	for _, row := range rows {
		status, channels := summarizeDelivery(row.Deliveries)
		items = append(items, order{
			row.ID, row.PublicReference, row.ProductName, row.Quantity, row.RetailTotalMinor,
			row.AgentProfitTotalMinor, row.DeliveryPhoneMask, row.PaymentState, row.FulfillmentState,
			status, channels, row.AgentName, row.CreatedAt,
		})
	}
	return httpx.JSON(w, http.StatusOK, struct {
		Items      []order    `json:"items"`
		Pagination httpx.Page `json:"pagination"`
	}{items, page})
}

// summarizeDelivery reduces messages, each written as channel:state, to one
// status for the order and one for each channel.
func summarizeDelivery(messages []string) (string, []channelDelivery) {
	var all []string
	var channels []channelDelivery
	states := map[string][]string{}
	for _, message := range messages {
		channel, state, _ := strings.Cut(message, ":")
		all = append(all, state)
		if states[channel] == nil {
			channels = append(channels, channelDelivery{Channel: channel})
		}
		states[channel] = append(states[channel], state)
	}
	for index, delivery := range channels {
		channels[index].Status = summarizeStates(states[delivery.Channel])
	}
	return cmp.Or(summarizeStates(all), "NOT_STARTED"), channels
}

func summarizeStates(states []string) string {
	switch different := slices.Compact(slices.Sorted(slices.Values(states))); {
	case len(different) == 0:
		return ""
	case len(different) == 1:
		return different[0]
	case slices.Contains(different, "UNKNOWN"):
		return "UNKNOWN"
	}
	return "PARTIAL"
}

type sales struct{ orders, units, profit, retail int64 }

func (s *Service) summarize(w http.ResponseWriter, r *http.Request, agentID string, window func(sales) any) error {
	sums, err := s.queries.SumPaidOrders(r.Context(), agentID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, map[string]any{
		"today":    window(sales{sums.TodayOrders, sums.TodayUnits, sums.TodayProfit, sums.TodayRetail}),
		"thisWeek": window(sales{sums.WeekOrders, sums.WeekUnits, sums.WeekProfit, sums.WeekRetail}),
		"total":    window(sales{sums.TotalOrders, sums.TotalUnits, sums.TotalProfit, sums.TotalRetail}),
	})
}

func agentWindow(sold sales) any {
	return struct {
		Orders int64 `json:"orderCount"`
		Units  int64 `json:"unitsSold"`
		Profit int64 `json:"profitMinor,string"`
	}{sold.orders, sold.units, sold.profit}
}

func staffWindow(sold sales) any {
	return struct {
		Orders         int64 `json:"orderCount"`
		Units          int64 `json:"unitsSold"`
		AgentProfit    int64 `json:"agentProfitMinor,string"`
		PlatformProfit int64 `json:"platformProfitMinor,string"`
		Retail         int64 `json:"retailTotalMinor,string"`
	}{sold.orders, sold.units, sold.profit, sold.retail - sold.profit, sold.retail}
}
