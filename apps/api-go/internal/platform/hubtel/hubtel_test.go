package hubtel

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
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
	for _, answer = range []string{`{"Status":0,"MessageId":"sms-7"}`, `{"Data":{"MessageId":"sms-7"}}`} {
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
