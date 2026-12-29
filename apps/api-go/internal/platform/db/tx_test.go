package db_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/dbtest"
)

func TestInTxTriesAgainAfterADeadlock(t *testing.T) {
	pool := dbtest.Migrated(t)
	if _, err := pool.Exec(t.Context(), `CREATE TABLE counter (id int PRIMARY KEY, value int);
		INSERT INTO counter VALUES (1, 0), (2, 0)`); err != nil {
		t.Fatal(err)
	}
	add := func(tx pgx.Tx, id int) error {
		_, err := tx.Exec(t.Context(), "UPDATE counter SET value = value + 1 WHERE id = $1", id)
		return err
	}
	var bothHoldOne, done sync.WaitGroup
	bothHoldOne.Add(2)
	runs := make([]int, 2)
	for index, order := range [][2]int{{1, 2}, {2, 1}} {
		done.Go(func() {
			_, err := db.InTx(t.Context(), pool, func(tx pgx.Tx) (none struct{}, err error) {
				runs[index]++
				if err := add(tx, order[0]); err != nil {
					return none, err
				}
				if runs[index] == 1 {
					bothHoldOne.Done()
					bothHoldOne.Wait()
				}
				return none, add(tx, order[1])
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	done.Wait()
	if runs[0]+runs[1] != 3 {
		t.Errorf("ran %v times", runs)
	}
	var total int
	if err := pool.QueryRow(t.Context(), "SELECT sum(value) FROM counter").Scan(&total); err != nil || total != 4 {
		t.Errorf("total %d, %v", total, err)
	}
}

func TestInTxUndoesFailedWork(t *testing.T) {
	pool := dbtest.Migrated(t)
	failure, runs := errors.New("no"), 0
	_, err := db.InTx(t.Context(), pool, func(tx pgx.Tx) (int, error) {
		runs++
		if _, err := tx.Exec(t.Context(), "INSERT INTO agent_tenant DEFAULT VALUES"); err != nil {
			t.Error(err)
		}
		return 0, failure
	})
	var tenants int
	_ = pool.QueryRow(context.Background(), "SELECT count(*) FROM agent_tenant").Scan(&tenants)
	if !errors.Is(err, failure) || runs != 1 || tenants != 0 {
		t.Errorf("err %v, %d runs, %d tenants", err, runs, tenants)
	}
}
