// Package paystack takes payments through Paystack.
package paystack

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/provider"
)

const (
	name    = "paystack"
	timeout = 10 * time.Second
)

type Client struct {
	settings config.Paystack
	provider *provider.Client
}

func New(settings config.Paystack) *Client {
	return &Client{settings, provider.NewClient(name, timeout)}
}

// Transaction is what Paystack says about a payment.
type Transaction struct {
	Reference string
	Status    string
	Amount    *int64 // in pesewas; nil when it is not a whole number
	Currency  string
	ID        string
}

// Initialize starts a payment and returns the access code that opens Paystack's
// checkout.
func (c *Client) Initialize(ctx context.Context, reference, email, currency string, amount int64) (string, error) {
	var started struct {
		Reference  string `json:"reference"`
		AccessCode string `json:"access_code"`
	}
	err := c.call(ctx, http.MethodPost, "/transaction/initialize", map[string]string{
		"email": email, "amount": strconv.FormatInt(amount, 10), "currency": currency, "reference": reference,
	}, &started)
	if err == nil && (started.Reference != reference || started.AccessCode == "") {
		err = provider.Unsure(name, http.StatusOK, "the answer is not a checkout for this payment")
	}
	return started.AccessCode, err
}

// Verify asks what became of a payment.
func (c *Client) Verify(ctx context.Context, reference string) (Transaction, error) {
	var found transaction
	err := c.call(ctx, http.MethodGet, "/transaction/verify/"+url.PathEscape(reference), nil, &found)
	if err == nil && (found.Reference != reference || found.Status == "") {
		err = provider.Unsure(name, http.StatusOK, "the answer is not about this payment")
	}
	return found.read(), err
}

func (c *Client) call(ctx context.Context, method, path string, body, data any) error {
	header := http.Header{"Authorization": {"Bearer " + string(c.settings.SecretKey)}}
	raw, err := c.provider.Call(ctx, method, c.settings.BaseURL+path, header, body)
	var answer struct {
		Status  bool           `json:"status"`
		Message string         `json:"message"`
		Data    jsontext.Value `json:"data"`
	}
	unreadable := json.Unmarshal(raw, &answer)
	if failure, ok := errors.AsType[*provider.Error](err); ok {
		if answer.Message != "" {
			failure.Reason = provider.Redact(answer.Message)
		}
		// Paystack may already be charging the buyer in these two cases.
		if failure.Status == http.StatusTooManyRequests ||
			strings.EqualFold(strings.TrimSpace(answer.Message), "charge attempted") {
			failure.Refused = false
		}
		return failure
	}
	if unreadable != nil || !answer.Status || json.Unmarshal(answer.Data, data) != nil {
		return provider.Unsure(name, http.StatusOK, "unexpected answer: "+answer.Message)
	}
	return nil
}

// transaction accepts numbers written as text, and unknown fields.
type transaction struct {
	Reference string         `json:"reference"`
	Status    string         `json:"status"`
	Amount    jsontext.Value `json:"amount"`
	Currency  string         `json:"currency"`
	ID        jsontext.Value `json:"id"`
}

func (t transaction) read() Transaction {
	result := Transaction{
		Reference: t.Reference, Status: t.Status, Currency: strings.ToUpper(t.Currency), ID: plain(t.ID),
	}
	if amount, err := strconv.ParseInt(plain(t.Amount), 10, 64); err == nil {
		result.Amount = &amount
	}
	return result
}

// plain returns a JSON number or string as text, and nothing for the rest.
func plain(value jsontext.Value) string {
	var text string
	switch value.Kind() {
	case '"':
		_ = json.Unmarshal(value, &text)
	case '0':
		text = string(value)
	}
	return text
}

// Event is a webhook.
type Event struct {
	Type        string
	Transaction Transaction
}

// Signed reports whether Paystack signed this exact webhook body.
func (c *Client) Signed(body []byte, signature string) bool {
	given, err := hex.DecodeString(signature)
	hash := hmac.New(sha512.New, []byte(c.settings.SecretKey))
	hash.Write(body)
	return err == nil && hmac.Equal(given, hash.Sum(nil))
}

// ReadEvent reads a webhook. Check its signature first.
func ReadEvent(body []byte) (Event, error) {
	var event struct {
		Event string         `json:"event"`
		Data  jsontext.Value `json:"data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return Event{}, err
	}
	if event.Event == "" || event.Data.Kind() != '{' {
		return Event{}, errors.New("no event or data")
	}
	var found transaction
	// Other kinds of event may use these names for something else.
	if json.Unmarshal(event.Data, &found) != nil {
		found = transaction{}
	}
	return Event{event.Event, found.read()}, nil
}
