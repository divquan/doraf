// Package catalog owns the list of products on sale.
package catalog

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/catalog/catalogdb"
	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
)

// Routes adds the public catalog, and lets administrators start and stop sales.
func Routes(router *httpx.Router, pool *pgxpool.Pool, people *identity.Service) {
	queries := catalogdb.New(pool)
	router.Handle("GET /v1/catalog/products", func(w http.ResponseWriter, r *http.Request) error {
		products, err := queries.ListAvailable(r.Context())
		if err != nil {
			return err
		}
		return httpx.JSON(w, http.StatusOK, products)
	})
	router.Handle("POST /v1/admin/products/{productId}/status",
		people.Staff(changeStatus(pool), identity.Administrator))
}

const (
	available   = "ACTIVE"
	unavailable = "UNAVAILABLE"
)

type statusChange struct{ status, reason string }

func changeStatus(pool *pgxpool.Pool) func(http.ResponseWriter, *http.Request, identity.Staff) error {
	return func(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
		productID, err := httpx.PathID(r, "productId")
		if err != nil {
			return err
		}
		body, err := httpx.Body(r, func(f *httpx.Fields) statusChange {
			return statusChange{f.OneOf("status", available, unavailable), identity.Reason(f)}
		})
		if err != nil {
			return err
		}
		ctx := r.Context()
		product, err := db.InTx(ctx, pool, func(tx pgx.Tx) (none catalogdb.SetProductStatusRow, err error) {
			queries := catalogdb.New(tx)
			previous, err := queries.LockProduct(ctx, productID)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				return none, httpx.NotFound("Product not found")
			case err != nil:
				return none, err
			case previous == body.status && previous == available:
				return none, httpx.Conflict("Product is already available")
			case previous == body.status:
				return none, httpx.Conflict("Product is already unavailable")
			}
			product, err := queries.SetProductStatus(ctx, catalogdb.SetProductStatusParams{
				ID: productID, Status: body.status,
			})
			if err != nil {
				return none, err
			}
			action := "PRODUCT_MADE_UNAVAILABLE"
			if body.status == available {
				action = "PRODUCT_MADE_AVAILABLE"
			}
			return product, operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
				Action: action, EntityType: "PRODUCT", EntityID: productID, Reason: body.reason,
				Metadata: map[string]string{"previousStatus": previous, "resultingStatus": body.status},
			})
		})
		if err != nil {
			return err
		}
		return httpx.JSON(w, http.StatusCreated, product)
	}
}

var products = []catalogdb.UpsertProductParams{
	{
		Code:            "BECE",
		Name:            "BECE Checker",
		ScopeDisclosure: "Checks BECE School and BECE Private candidate results across all years.",
		DisplayOrder:    1,
	},
	{
		Code: "WASSCE",
		Name: "WASSCE Checker",
		ScopeDisclosure: "Checks WASSCE School candidate results across all years. " +
			"It does not check BECE or private-candidate results.",
		DisplayOrder: 2,
	},
	{
		Code: "NOVDEC_PRIVATE",
		Name: "NOV/DEC Private Checker",
		ScopeDisclosure: "Checks WASSCE Private, ABCE, and GBCE candidate results " +
			"across all years.",
		DisplayOrder: 3,
	},
}

// Seed creates the three products, unavailable until an administrator sells
// them. Running it again only refreshes their wording.
func Seed(ctx context.Context, database catalogdb.DBTX) error {
	queries := catalogdb.New(database)
	for _, product := range products {
		if err := queries.UpsertProduct(ctx, product); err != nil {
			return err
		}
	}
	return nil
}
