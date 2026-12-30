package inventory

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
)

func TestBatchesTakeTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service := New(nil, testKeys)
		running, most, finish := 0, 0, make(chan struct{})
		handler := service.inTurn(func(http.ResponseWriter, *http.Request, identity.Staff) error {
			running++
			most = max(most, running)
			<-finish
			running--
			return nil
		})
		call := func(ctx context.Context) error {
			return handler(nil, httptest.NewRequestWithContext(ctx, "POST", "/", nil), identity.Staff{})
		}
		for range 3 {
			go call(t.Context()) //nolint:errcheck // Counted instead.
		}
		synctest.Wait()

		gone, leave := context.WithCancel(t.Context())
		left := make(chan error, 1)
		go func() { left <- call(gone) }()
		leave()
		if <-left == nil {
			t.Error("a caller who left still had a turn")
		}
		for range 3 {
			finish <- struct{}{}
			synctest.Wait()
		}
		if most != 1 || running != 0 || len(service.turn) != 0 {
			t.Errorf("%d ran at once, %d still run", most, running)
		}
	})
}
