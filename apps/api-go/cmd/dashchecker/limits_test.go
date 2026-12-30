package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
)

// Without a database every accepted request fails, but not with a 429.
func TestEveryLimitIsOnARoute(t *testing.T) {
	router := newApp(nil, config.Config{}, slog.New(slog.DiscardHandler)).router()
	for pattern, limit := range limits {
		method, path, _ := strings.Cut(pattern, " ")
		for sent := range limit.Count + 1 {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(method, path, nil))
			if refused := response.Code == http.StatusTooManyRequests; refused != (sent == limit.Count) {
				t.Errorf("%s: request %d got %d", pattern, sent+1, response.Code)
				break
			}
		}
	}
}
