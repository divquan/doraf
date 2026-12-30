package paystack

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
)

func TestPayouts(t *testing.T) {
	var got string
	status, answer := 200, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.RequestURI() + " " + string(body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	client := New(config.Paystack{SecretKey: "sk_test_key", BaseURL: server.URL})
	account := Account{Number: "233201234567", Network: "TELECEL"}
	transfer := func(ctx context.Context) (string, error) {
		found, err := client.StartTransfer(ctx, "WD-1", "RCP_1", "Payout", 1500)
		return found.Status, err
	}
	refund := func(ctx context.Context) (string, error) {
		found, err := client.Refund(ctx, "PAY-1", "GHS", "Paid twice", 1500)
		return found.ID, err
	}

	for _, test := range []struct {
		name   string
		call   func(context.Context) (string, error)
		answer string
		result string
		sent   []string
	}{
		{"account name", func(ctx context.Context) (string, error) { return client.AccountName(ctx, account) },
			`{"account_name":"AMA"}`, "AMA", []string{"GET /bank/resolve?account_number=0201234567&bank_code=VOD"}},
		{"recipient", func(ctx context.Context) (string, error) { return client.CreateRecipient(ctx, account, "AMA") },
			`{"recipient_code":"RCP_1"}`, "RCP_1", []string{`"account_number":"0201234567"`, `"bank_code":"VOD"`, `"mobile_money"`}},
		{"transfer", transfer, `{"reference":"WD-1","status":"OTP","amount":1500}`, "otp",
			[]string{"POST /transfer ", `"amount":"1500"`, `"recipient":"RCP_1"`, `"reference":"WD-1"`}},
		{"refund", refund, `{"id":7,"status":"pending","amount":1500,"transaction":{"id":9}}`, "7",
			[]string{"POST /refund ", `"amount":"1500"`, `"transaction":"PAY-1"`}},
	} {
		status, answer = 200, `{"status":true,"data":`+test.answer+`}`
		if result, err := test.call(t.Context()); result != test.result || err != nil {
			t.Errorf("%s: %q, %v", test.name, result, err)
		}
		for _, part := range test.sent {
			if !strings.Contains(got, part) {
				t.Errorf("%s: sent %s without %s", test.name, got, part)
			}
		}
		// Only a clear no may free the money. All else has to be looked up.
		for _, trouble := range []struct {
			status  int
			answer  string
			refused bool
			unknown bool
		}{
			{400, `{"status":false,"message":"Your balance is not enough"}`, true, false},
			{404, `{"status":false,"message":"Not here"}`, true, true},
			{400, `{"status":false,"message":"Transfer not found"}`, true, true},
			{429, `{}`, false, false},
			{500, `{"status":false,"message":"not found"}`, false, false},
			{200, `{"status":true,"data":{}}`, false, false},
			{200, `not JSON`, false, false},
		} {
			status, answer = trouble.status, trouble.answer
			_, err := test.call(t.Context())
			if err == nil || Refused(err) != trouble.refused || Unknown(err) != trouble.unknown {
				t.Errorf("%s after %d %s: %v", test.name, trouble.status, trouble.answer, err)
			}
		}
	}

	status, answer = 200, `{"status":true,"data":{"reference":"WD-2","status":"success","amount":1500}}`
	if _, err := transfer(t.Context()); err == nil || Refused(err) {
		t.Errorf("believed an answer about another transfer: %v", err)
	}
}

func TestFindsTheRefundOfAPayment(t *testing.T) {
	answer := `{"status":true,"data":[
		{"id":1,"status":"Processed","amount":1500,"transaction":9},
		{"id":2,"status":"failed","amount":1500,"transaction_reference":"PAY-2"},
		{"id":3,"status":"pending","amount":1500}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	found, err := New(config.Paystack{SecretKey: "sk_test_key", BaseURL: server.URL}).Refunds(t.Context(), "9")
	if err != nil || len(found) != 3 || found[0].Status != "processed" || *found[0].Amount != 1500 {
		t.Fatalf("%+v, %v", found, err)
	}
	for index, test := range []struct {
		names []string
		is    bool
	}{{[]string{"9", "PAY-1"}, true}, {[]string{"8", "PAY-2"}, true}, {[]string{"", ""}, false}} {
		if found[index].Of(test.names...) != test.is {
			t.Errorf("refund %d of %v is not %v", index, test.names, test.is)
		}
	}
}
