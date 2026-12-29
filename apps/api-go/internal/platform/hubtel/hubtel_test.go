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
	send := func() error { return client.Send(t.Context(), "233241234567", "Hello") }

	if err := send(); err != nil {
		t.Error(err)
	}
	const want = `id:secret {"From":"Shop","To":"233241234567","Content":"Hello","Type":0,"RegisteredDelivery":true}`
	if got != want {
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
