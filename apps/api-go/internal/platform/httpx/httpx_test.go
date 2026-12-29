package httpx

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, r *http.Request) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var logs bytes.Buffer
	router := NewRouter(slog.New(slog.NewJSONHandler(&logs, nil)))
	router.Handle("GET /orders/{reference}", func(w http.ResponseWriter, _ *http.Request) error {
		return JSON(w, http.StatusOK, []string(nil))
	})
	router.Handle("GET /known", func(w http.ResponseWriter, _ *http.Request) error {
		w.Header().Set("Cache-Control", "no-store")
		return &Error{http.StatusBadRequest, []string{"name must be a string"}}
	})
	router.Handle("GET /unknown", func(http.ResponseWriter, *http.Request) error {
		return errors.New("secret detail")
	})
	router.Handle("GET /panic", func(http.ResponseWriter, *http.Request) error { panic("secret detail") })
	router.Handle("GET /encode", func(w http.ResponseWriter, _ *http.Request) error {
		return JSON(w, http.StatusOK, func() {})
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, r)
	return recorder, logs.String()
}

func TestResponses(t *testing.T) {
	const internal = `{"message":"Internal server error","statusCode":500}`
	cases := []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/orders/1", 200, `[]`},
		{"GET", "/known", 400, `{"message":["name must be a string"],"error":"Bad Request","statusCode":400}`},
		{"GET", "/unknown", 500, internal},
		{"GET", "/panic", 500, internal},
		{"GET", "/encode", 500, internal},
		{"GET", "/missing?a=1", 404, `{"message":"Cannot GET /missing?a=1","error":"Not Found","statusCode":404}`},
		{"POST", "/known", 404, `{"message":"Cannot POST /known","error":"Not Found","statusCode":404}`},
	}
	for _, test := range cases {
		t.Run(test.method+test.path, func(t *testing.T) {
			got, _ := serve(t, httptest.NewRequest(test.method, test.path, nil))
			if got.Code != test.status || got.Body.String() != test.body {
				t.Errorf("got %d %s", got.Code, got.Body)
			}
			if kind := got.Header().Get("Content-Type"); kind != "application/json; charset=utf-8" {
				t.Errorf("content type %q", kind)
			}
		})
	}
	if got, _ := serve(t, httptest.NewRequest("GET", "/known", nil)); got.Header().Get("Cache-Control") != "no-store" {
		t.Error("an error response lost its cache header")
	}
}

func TestLogsNoRequestDetails(t *testing.T) {
	_, logs := serve(t, httptest.NewRequest("GET", "/orders/reference-1?token=abc", nil))
	if !strings.Contains(logs, `"route":"GET /orders/{reference}","status":200`) ||
		strings.Contains(logs, "reference-1") || strings.Contains(logs, "abc") {
		t.Error(logs)
	}
	for _, path := range []string{"/unknown", "/panic"} {
		if _, logs := serve(t, httptest.NewRequest("GET", path, nil)); !strings.Contains(logs, "secret detail") ||
			!strings.Contains(logs, `"level":"ERROR"`) {
			t.Errorf("the cause is missing from the log: %s", logs)
		}
	}
}

func TestRequestID(t *testing.T) {
	for given, kept := range map[string]bool{"abc-1.2_3": true, "": false, "a b": false, strings.Repeat("a", 101): false} {
		r := httptest.NewRequest("GET", "/known", nil)
		r.Header.Set("X-Request-Id", given)
		got, logs := serve(t, r)
		id := got.Header().Get("X-Request-Id")
		if (id == given) != kept || len(id) == 0 || !strings.Contains(logs, id) {
			t.Errorf("given %q, got %q", given, id)
		}
	}
}
