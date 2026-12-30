package loops

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
)

func TestSend(t *testing.T) {
	var got string
	status, answer := 200, `{"success":true,"id":"mail-7"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Header.Get("Authorization") + " " + r.Header.Get("Idempotency-Key") + " " + string(body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	client := New(&config.Loops{APIKey: "key", URL: server.URL})
	send := func() (string, error) {
		return client.Send(t.Context(), "template", "ama@example.com", "mail-1", map[string]int{"quantity": 1})
	}
	if id, err := send(); id != "mail-7" || err != nil {
		t.Errorf("%q, %v", id, err)
	}
	const want = `Bearer key mail-1 {"transactionalId":"template","email":"ama@example.com","dataVariables":{"quantity":1}}`
	if got != want {
		t.Errorf("sent %s", got)
	}
	answer = "sent"
	if _, err := send(); err != nil {
		t.Error(err)
	}
	status = 400
	if _, err := send(); err == nil {
		t.Error("no error when Loops refuses")
	}
	if New(nil) != nil {
		t.Error("a client without settings")
	}
}
