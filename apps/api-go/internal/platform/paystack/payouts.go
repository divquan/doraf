package paystack

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/divquan/doraf/apps/api-go/internal/platform/provider"
)

// Account is a Mobile Money account.
type Account struct {
	Number  string // 233XXXXXXXXX
	Network string // one of Networks
}

// Networks are the ones that Paystack can pay to.
var Networks = []string{"MTN", "TELECEL", "AIRTELTIGO"}

var bankCodes = map[string]string{"MTN": "MTN", "TELECEL": "VOD", "AIRTELTIGO": "ATL"}

func (a Account) local() string { return "0" + strings.TrimPrefix(a.Number, "233") }

// AccountName asks whose account it is.
func (c *Client) AccountName(ctx context.Context, account Account) (string, error) {
	var found struct {
		Name string `json:"account_name"`
	}
	query := url.Values{"account_number": {account.local()}, "bank_code": {bankCodes[account.Network]}}
	err := c.call(ctx, http.MethodGet, "/bank/resolve?"+query.Encode(), nil, &found)
	if err == nil && found.Name == "" {
		err = provider.Unsure(name, http.StatusOK, "the account has no name")
	}
	return found.Name, err
}

// CreateRecipient returns the code that stands for an account in a transfer.
func (c *Client) CreateRecipient(ctx context.Context, account Account, accountName string) (string, error) {
	var created struct {
		Code string `json:"recipient_code"`
	}
	err := c.call(ctx, http.MethodPost, "/transferrecipient", map[string]string{
		"type": "mobile_money", "name": accountName, "account_number": account.local(),
		"bank_code": bankCodes[account.Network], "currency": "GHS",
	}, &created)
	if err == nil && created.Code == "" {
		err = provider.Unsure(name, http.StatusOK, "the answer has no recipient")
	}
	return created.Code, err
}

// Transfer is what Paystack says about money we send.
type Transfer struct {
	Reference string
	Code      string
	Status    string
	Amount    *int64 // in pesewas; nil when it is not a whole number
	Currency  string
}

// StartTransfer sends money. Paystack treats the same reference as the same
// transfer, so an unclear answer may be followed by the same call.
func (c *Client) StartTransfer(ctx context.Context, reference, recipient, reason string, amount int64) (Transfer, error) {
	return c.transfer(ctx, http.MethodPost, "/transfer", reference, map[string]string{
		"source": "balance", "amount": strconv.FormatInt(amount, 10), "reference": reference,
		"recipient": recipient, "reason": reason, "currency": "GHS",
	})
}

// VerifyTransfer asks what became of a transfer.
func (c *Client) VerifyTransfer(ctx context.Context, reference string) (Transfer, error) {
	return c.transfer(ctx, http.MethodGet, "/transfer/verify/"+url.PathEscape(reference), reference, nil)
}

// FinishTransfer passes on the code that Paystack sent to the business owner.
func (c *Client) FinishTransfer(ctx context.Context, reference, transferCode, otp string) (Transfer, error) {
	return c.transfer(ctx, http.MethodPost, "/transfer/finalize_transfer", reference,
		map[string]string{"transfer_code": transferCode, "otp": otp})
}

func (c *Client) transfer(ctx context.Context, method, path, reference string, body any) (Transfer, error) {
	var found struct {
		transaction
		Code string `json:"transfer_code"`
	}
	if err := c.call(ctx, method, path, body, &found); err != nil {
		return Transfer{}, err
	}
	if found.Reference != reference || found.Status == "" {
		return Transfer{}, provider.Unsure(name, http.StatusOK, "the answer is not about this transfer")
	}
	read := found.read()
	return Transfer{reference, found.Code, strings.ToLower(found.Status), read.Amount, read.Currency}, nil
}

// Unknown reports whether Paystack answered that it has no such thing.
func Unknown(err error) bool {
	failure, ok := errors.AsType[*provider.Error](err)
	return ok && failure.Refused &&
		(failure.Status == http.StatusNotFound || strings.Contains(strings.ToLower(failure.Reason), "not found"))
}

// Refused reports whether Paystack certainly did not do it.
func Refused(err error) bool {
	failure, ok := errors.AsType[*provider.Error](err)
	return ok && failure.Refused
}

// Refund is what Paystack says about money we pay back.
type Refund struct {
	ID       string
	Status   string
	Amount   *int64
	Currency string
	payment  [2]string
}

// Of reports whether it pays back this payment, given by any of its names.
func (r Refund) Of(payment ...string) bool {
	return slices.ContainsFunc(payment, func(name string) bool {
		return name != "" && slices.Contains(r.payment[:], name)
	})
}

type refund struct {
	ID               jsontext.Value `json:"id"`
	Status           string         `json:"status"`
	Amount           jsontext.Value `json:"amount"`
	Currency         string         `json:"currency"`
	Payment          jsontext.Value `json:"transaction"` // sometimes a whole object
	PaymentReference string         `json:"transaction_reference"`
}

func (r refund) read() Refund {
	same := transaction{Status: r.Status, Amount: r.Amount, Currency: r.Currency, ID: r.ID}.read()
	return Refund{
		same.ID, strings.ToLower(r.Status), same.Amount, same.Currency,
		[2]string{plain(r.Payment), r.PaymentReference},
	}
}

// Refund pays a whole payment back. Nothing tells Paystack that two calls are
// the same, so after an unclear answer look for the refund instead.
func (c *Client) Refund(ctx context.Context, payment, currency, note string, amount int64) (Refund, error) {
	var created refund
	err := c.call(ctx, http.MethodPost, "/refund", map[string]string{
		"transaction": payment, "amount": strconv.FormatInt(amount, 10), "currency": currency, "merchant_note": note,
	}, &created)
	return checked(created.read(), err)
}

// GetRefund asks what became of a refund.
func (c *Client) GetRefund(ctx context.Context, id string) (Refund, error) {
	var found refund
	err := c.call(ctx, http.MethodGet, "/refund/"+url.PathEscape(id), nil, &found)
	return checked(found.read(), err)
}

func checked(found Refund, err error) (Refund, error) {
	if err == nil && (found.ID == "" || found.Status == "") {
		err = provider.Unsure(name, http.StatusOK, "the answer is not about a refund")
	}
	return found, err
}

// Refunds lists what was paid back for a payment, by Paystack's own ID for it
// or by our reference.
func (c *Client) Refunds(ctx context.Context, transaction string) ([]Refund, error) {
	var found []refund
	query := url.Values{"transaction": {transaction}, "perPage": {"100"}}
	err := c.call(ctx, http.MethodGet, "/refund?"+query.Encode(), nil, &found)
	refunds := make([]Refund, len(found))
	for index, item := range found {
		refunds[index] = item.read()
	}
	return refunds, err
}
