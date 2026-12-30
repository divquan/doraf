package paystack

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/provider"
)

func TestStartsAndVerifiesPayments(t *testing.T) {
	var got string
	status, answer := 200, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization") + " " + string(body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	client := New(config.Paystack{SecretKey: "sk_test_key", BaseURL: server.URL})
	start := func() (string, error) {
		return client.Initialize(t.Context(), "REF-1", "233241234567@example.com", "GHS", 1500)
	}

	answer = `{"status":true,"data":{"reference":"REF-1","access_code":"code"}}`
	if code, err := start(); code != "code" || err != nil {
		t.Errorf("%q, %v", code, err)
	}
	for _, part := range []string{
		"POST /transaction/initialize Bearer sk_test_key", `"amount":"1500"`, `"reference":"REF-1"`,
	} {
		if !strings.Contains(got, part) {
			t.Errorf("sent %s without %s", got, part)
		}
	}

	for _, test := range []struct {
		status  int
		answer  string
		refused bool
	}{
		{400, `{"status":false,"message":"Invalid amount"}`, true},
		{400, `{"status":false,"message":" Charge Attempted "}`, false},
		{401, `not JSON`, true},
		{429, `{}`, false},
		{502, `{}`, false},
		{200, `{"status":false}`, false},
		{200, `{"status":true,"data":{"reference":"REF-2","access_code":"code"}}`, false},
		{200, `{"status":true,"data":{"reference":"REF-1"}}`, false},
		{200, `{"status":true}`, false},
	} {
		status, answer = test.status, test.answer
		_, err := start()
		if failure, ok := errors.AsType[*provider.Error](err); !ok || failure.Refused != test.refused {
			t.Errorf("%d %s: %v", test.status, test.answer, err)
		}
	}

	status = 200
	for text, amount := range map[string]int64{`1500`: 1500, `"1500"`: 1500, `15.5`: -1, `null`: -1} {
		answer = `{"status":true,"data":{"reference":"REF-1","status":"success","currency":"ghs","id":9007199254740993,"amount":` + text + `}}`
		found, err := client.Verify(t.Context(), "REF-1")
		if err != nil || found.Status != "success" || found.Currency != "GHS" || found.ID != "9007199254740993" {
			t.Errorf("%+v, %v", found, err)
		}
		if known := found.Amount != nil; known != (amount > 0) || known && *found.Amount != amount {
			t.Errorf("amount %s read as %v", text, found.Amount)
		}
	}
	answer = `{"status":true,"data":{"reference":"REF-2","status":"success"}}`
	if _, err := client.Verify(t.Context(), "REF-1"); err == nil {
		t.Error("accepted another payment")
	}
}

func TestWebhooks(t *testing.T) {
	client := New(config.Paystack{SecretKey: "sk_test_key"})
	body := []byte(`{"event":"charge.success","data":{"id":7,"reference":"REF-1","status":"success","amount":100,"extra":{}}}`)
	hash := hmac.New(sha512.New, []byte("sk_test_key"))
	hash.Write(body)
	signature := hex.EncodeToString(hash.Sum(nil))
	if !client.Signed(body, signature) {
		t.Error("refused a good signature")
	}
	for _, bad := range []string{"", "zz", signature[:126], "00" + signature[2:]} {
		if client.Signed(body, bad) {
			t.Errorf("accepted %q", bad)
		}
	}
	if client.Signed(append(body, ' '), signature) {
		t.Error("accepted another body")
	}
	event, err := ReadEvent(body)
	if err != nil || event.Type != "charge.success" || event.Transaction.Reference != "REF-1" ||
		event.Transaction.ID != "7" || *event.Transaction.Amount != 100 {
		t.Errorf("%+v, %v", event, err)
	}
	if event, err := ReadEvent([]byte(`{"event":"other","data":{"status":{"code":1}}}`)); err != nil || event.Transaction.Status != "" {
		t.Errorf("an event of another shape: %+v, %v", event, err)
	}
	for _, bad := range []string{"", "{", "[]", `{"event":"x"}`, `{"data":{}}`, `{"event":"x","data":[]}`} {
		if _, err := ReadEvent([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
