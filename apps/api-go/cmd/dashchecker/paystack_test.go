package main

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakePaystack moves pretend money. Like the real one, it refuses a second
// transfer with the same reference, but gladly refunds a payment twice.
type fakePaystack struct {
	url       string
	mutex     sync.Mutex
	payments  map[string]*fakePayment
	transfers map[string]*fakeTransfer
	refunds   []*fakeRefund
	refuse    int           // answers this status to the next request to start a payment
	trouble   func() string // what goes wrong with the next transfer or refund
}

const (
	refused  = "refused"  // it does not happen, and the answer says so
	lost     = "lost"     // it does not happen, and there is no answer
	answered = "answered" // it does happen, but the answer is lost
)

type fakePayment struct {
	status string
	amount string
	opened int
}

type fakeTransfer struct {
	Reference string `json:"reference"`
	Code      string `json:"transfer_code"`
	Status    string `json:"status"`
	Amount    int    `json:"amount"`
	Currency  string `json:"currency"`
	recipient string
}

type fakeRefund struct {
	ID       int    `json:"id"`
	Payment  string `json:"transaction_reference"`
	Status   string `json:"status"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
}

func newFakePaystack(t *testing.T) *fakePaystack {
	fake := &fakePaystack{payments: map[string]*fakePayment{}, transfers: map[string]*fakeTransfer{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	fake.url = server.URL
	return fake
}

func (p *fakePaystack) set(reference, status string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.payments[reference].status = status
}

// change lets a test look at everything, or alter it.
func (p *fakePaystack) change(work func()) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	work()
}

func (p *fakePaystack) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	var body struct {
		Amount, Reference, Transaction, Recipient, Currency string
		AccountNumber                                       string `json:"account_number"`
	}
	_ = json.UnmarshalRead(r.Body, &body, json.MatchCaseInsensitiveNames(true))
	amount, _ := strconv.Atoi(body.Amount)
	reply := func(data any) {
		encoded, _ := json.Marshal(map[string]any{"status": true, "data": data})
		_, _ = w.Write(encoded)
	}
	fail := func(status int, message string) {
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"status":false,"message":%q}`, message)
	}
	// money does what moves money, unless there is trouble.
	money := func(move func() any) {
		problem := ""
		if p.trouble != nil {
			problem = p.trouble()
		}
		switch problem {
		case refused:
			fail(http.StatusBadRequest, "Your balance is not enough")
		case lost:
			panic(http.ErrAbortHandler)
		case answered:
			move()
			panic(http.ErrAbortHandler)
		default:
			reply(move())
		}
	}
	switch path := r.URL.Path; {
	case path == "/transaction/initialize":
		if p.refuse != 0 {
			w.WriteHeader(p.refuse)
			p.refuse = 0
			return
		}
		payment := p.payments[body.Reference]
		if payment == nil {
			payment = &fakePayment{status: "ongoing", amount: body.Amount}
			p.payments[body.Reference] = payment
		}
		payment.opened++
		reply(map[string]string{"reference": body.Reference, "access_code": "code"})
	case strings.HasPrefix(path, "/transaction/verify/"):
		reference := strings.TrimPrefix(path, "/transaction/verify/")
		payment := p.payments[reference]
		if payment == nil {
			fail(http.StatusNotFound, "Transaction reference not found")
			return
		}
		amount, _ := strconv.Atoi(payment.amount)
		reply(map[string]any{
			"id": reference, "reference": reference, "status": payment.status, "amount": amount, "currency": "GHS",
		})
	case path == "/bank/resolve":
		reply(map[string]string{"account_name": "AMA"})
	case path == "/transferrecipient":
		reply(map[string]string{"recipient_code": "RCP_" + body.AccountNumber})
	case path == "/transfer":
		if p.transfers[body.Reference] != nil {
			fail(http.StatusBadRequest, "Please provide a unique reference")
			return
		}
		money(func() any {
			transfer := &fakeTransfer{
				body.Reference, "TRF_" + body.Reference, "pending", amount, body.Currency, body.Recipient,
			}
			p.transfers[body.Reference] = transfer
			return transfer
		})
	case strings.HasPrefix(path, "/transfer/verify/"):
		transfer := p.transfers[strings.TrimPrefix(path, "/transfer/verify/")]
		if transfer == nil {
			fail(http.StatusNotFound, "Transfer not found")
			return
		}
		reply(transfer)
	case path == "/refund" && r.Method == "POST":
		money(func() any {
			refund := &fakeRefund{len(p.refunds) + 1, body.Transaction, "pending", amount, body.Currency}
			p.refunds = append(p.refunds, refund)
			return refund
		})
	case path == "/refund":
		found := []*fakeRefund{}
		for _, refund := range p.refunds {
			if refund.Payment == r.URL.Query().Get("transaction") {
				found = append(found, refund)
			}
		}
		reply(found)
	case strings.HasPrefix(path, "/refund/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(path, "/refund/"))
		reply(p.refunds[id-1])
	default:
		fail(http.StatusNotFound, "no such route")
	}
}
