package provider_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/provider"
)

func TestCallTellsARefusalFromNotKnowing(t *testing.T) {
	status := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(200 * time.Millisecond)
		}
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"message": "cannot send PIN 1234"}`)
	}))
	defer server.Close()
	client := provider.NewClient("someone", 100*time.Millisecond)
	call := func(path string) *provider.Error {
		_, err := client.Call(t.Context(), "POST", server.URL+path, nil, map[string]int{"a": 1})
		failure, _ := errors.AsType[*provider.Error](err)
		return failure
	}
	for code, refused := range map[int]bool{
		302: false, 400: true, 401: true, 404: true, 408: false, 422: true, 429: true, 500: false, 503: false,
	} {
		status = code
		failure := call("/")
		if failure == nil || failure.Refused != refused || failure.Status != code {
			t.Errorf("%d: %+v", code, failure)
		} else if strings.Contains(failure.Error(), "PIN") {
			t.Errorf("%d repeats the answer: %v", code, failure)
		}
	}
	status = 200
	if failure := call("/"); failure != nil {
		t.Error(failure)
	}
	if failure := call("/slow"); failure == nil || failure.Refused {
		t.Errorf("no answer in time: %+v", failure)
	}
	server.Close()
	if failure := call("/"); failure == nil || failure.Refused {
		t.Errorf("no answer at all: %+v", failure)
	}
}

func TestReasonsHaveNoContacts(t *testing.T) {
	text := provider.Refuse("someone", 400, "no 0241234567,\n+233241234567, or Ama@example.com "+strings.Repeat("é", 300)).Error()
	if strings.Contains(text, "24123") || strings.Contains(text, "Ama") || !strings.HasSuffix(text, "é…") {
		t.Error(text)
	}
}
