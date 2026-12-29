package operations_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/dbtest"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
)

func TestARepeatedRequestIsCarriedOutOnce(t *testing.T) {
	pool := dbtest.Migrated(t)
	request := operations.Request{Scope: "test", Key: "key-0001", Operation: "MAKE", Content: map[string]int{"a": 1}}
	var made atomic.Int32
	carryOut := func(request operations.Request) (string, error) {
		return db.InTx(t.Context(), pool, func(tx pgx.Tx) (string, error) {
			earlier, err := operations.Once(t.Context(), tx, request)
			if err != nil || earlier != "" {
				return earlier, err
			}
			made.Add(1)
			return "result", operations.Done(t.Context(), tx, request, "result")
		})
	}
	var sent sync.WaitGroup
	for range 10 {
		sent.Go(func() {
			if got, err := carryOut(request); got != "result" || err != nil {
				t.Errorf("%q, %v", got, err)
			}
		})
	}
	sent.Wait()
	if made.Load() != 1 {
		t.Errorf("carried out %d times", made.Load())
	}

	request.Content = map[string]int{"a": 2}
	_, err := carryOut(request)
	if known, ok := errors.AsType[*httpx.Error](err); !ok || known.Status != 409 {
		t.Errorf("another request with the same key: %v", err)
	}
}
