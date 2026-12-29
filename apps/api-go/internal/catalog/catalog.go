// Package catalog owns the list of products on sale.
package catalog

import (
	"context"
	"net/http"

	"github.com/divquan/doraf/apps/api-go/internal/catalog/catalogdb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
)

// Routes adds the public catalog.
func Routes(router *httpx.Router, database catalogdb.DBTX) {
	queries := catalogdb.New(database)
	router.Handle("GET /v1/catalog/products", func(w http.ResponseWriter, r *http.Request) error {
		products, err := queries.ListAvailable(r.Context())
		if err != nil {
			return err
		}
		return httpx.JSON(w, http.StatusOK, products)
	})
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
