package hubtel

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/divquan/doraf/apps/api/internal/platform/config"
)

func TestSend(t *testing.T) {
	var got string
	status, answer := 201, `{"Status":0}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, _ := r.BasicAuth()
		body, _ := io.ReadAll(r.Body)
		got = user + ":" + password + " " + string(body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	client := New(&config.Hubtel{ClientID: "id", ClientSecret: "secret", SenderID: "Shop", URL: server.URL})
	reference := ""
	send := func() error {
		id, err := client.Send(t.Context(), "233241234567", "Hello", reference)
		if err == nil && id != "" && id != "sms-7" {
			t.Errorf("Hubtel's ID was %q", id)
		}
		return err
	}

	if err := send(); err != nil {
		t.Error(err)
	}
	const want = `id:secret {"From":"Shop","To":"233241234567","Content":"Hello","Type":0,"RegisteredDelivery":true}`
	if got != want {
		t.Errorf("sent %s", got)
	}
	reference = "sms-1"
	for _, answer = range []string{`{"Status":0,"MessageId":"sms-7"}`, `{"Data":{"MessageId":"sms-7"}}`, `{"messageId":"sms-7"}`} {
		if id, err := client.Send(t.Context(), "233241234567", "Hello", reference); id != "sms-7" || err != nil {
			t.Errorf("%s: %q, %v", answer, id, err)
		}
	}
	if !strings.Contains(got, `"ClientReference":"sms-1"`) {
		t.Errorf("sent %s", got)
	}
	for _, refusal := range []struct {
		status int
		answer string
	}{{500, "{}"}, {200, `{"Status":4}`}} {
		status, answer = refusal.status, refusal.answer
		if err := send(); err == nil || strings.Contains(err.Error(), "2332") {
			t.Errorf("%+v: %v", refusal, err)
		}
	}
	if status, answer = 200, "sent"; send() != nil {
		t.Error("an answer that is not JSON counts as a failure")
	}
	server.Close()
	if send() == nil {
		t.Error("no error when Hubtel cannot be reached")
	}
	if New(nil) != nil {
		t.Error("a client without settings")
	}
}

func TestLogsSayWhatHubtelSaidWithoutSecrets(t *testing.T) {
	const voucher = "Dashchecker WASSCE 1/1: Serial WGR9876543 PIN 1234-5678-9012. Order DC-77AB."
	for _, test := range []struct {
		status       int
		answer, want string
	}{
		{401, `{"message":"Invalid credentials"}`, `Unauthorized: {"message":"Invalid credentials"}`},
		{400, "Sender ID not approved", "Bad Request: Sender ID not approved"},
		{503, "", "Service Unavailable"},
		{200, `{"Status":4,"Message":"No credit"}`, `message status 4: {"Status":4,"Message":"No credit"}`},
		{400, "bad pin 1234-5678-9012 of WGR9876543 to 233241234567", "Bad Request: bad pin [hidden] of [hidden] to [phone]"},
		{400, `{"Content":"` + voucher[:50] + `"}`, "Bad Request: [an answer that repeats the message]"},
		{403, "no access for id:top-secret, top-secret, aWQ6dG9wLXNlY3JldA==", "Forbidden: no access for id:[hidden], [hidden], [hidden]"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
			_, _ = io.WriteString(w, test.answer)
		}))
		client := New(&config.Hubtel{ClientID: "id", ClientSecret: "top-secret", SenderID: "Shop", URL: server.URL})
		_, err := client.Send(t.Context(), "233241234567", voucher, "")
		server.Close()
		if err == nil || !strings.HasSuffix(err.Error(), ": "+test.want) {
			t.Errorf("%d %s: %v", test.status, test.answer, err)
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"messageId":"sms-9","code":"482913"}`)
	}))
	defer server.Close()
	client := New(&config.Hubtel{ClientID: "id", ClientSecret: "top-secret", SenderID: "Shop", URL: server.URL})
	answer, err := client.SendCode(t.Context(), "233241234567", "482913", 5*time.Minute)
	if err != nil || answer != `{"messageId":"sms-9","code":"[hidden]"}` {
		t.Errorf("%s, %v", answer, err)
	}
}
