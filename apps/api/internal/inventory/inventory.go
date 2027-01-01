// Package inventory owns the vouchers in stock. It never shows a whole serial
// number or PIN; staff see only the last characters.
package inventory

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api/internal/identity"
	"github.com/divquan/doraf/apps/api/internal/inventory/inventorydb"
	"github.com/divquan/doraf/apps/api/internal/platform/config"
	"github.com/divquan/doraf/apps/api/internal/platform/httpx"
)

type Service struct {
	pool    *pgxpool.Pool
	queries *inventorydb.Queries
	keys    config.Keys
	turn    chan struct{} // full while a whole batch is in memory
}

func New(pool *pgxpool.Pool, keys config.Keys) *Service {
	return &Service{pool, inventorydb.New(pool), keys, make(chan struct{}, 1)}
}

func (s *Service) Routes(router *httpx.Router, people *identity.Service) {
	router.Handle("GET /v1/admin/inventory",
		people.Staff(s.overview, identity.Administrator, identity.Support))
	router.Handle("GET /v1/admin/inventory/batches/{batchId}",
		people.Staff(s.inTurn(s.batch), identity.Administrator, identity.Support))
	router.HandleUpTo(maxImportBody, "POST /v1/admin/inventory/imports/preview",
		people.Staff(s.inTurn(s.preview), identity.Administrator))
	router.HandleUpTo(maxImportBody, "POST /v1/admin/inventory/imports",
		people.Staff(s.inTurn(s.add), identity.Administrator))
	router.Handle("POST /v1/admin/inventory/batches/{batchId}/test-agents",
		people.Staff(s.restrict, identity.Administrator))
	router.Handle("POST /v1/admin/inventory/batches/{batchId}/removal",
		people.Staff(s.remove, identity.Administrator))
}

type staffHandler = func(http.ResponseWriter, *http.Request, identity.Staff) error

// inTurn handles one whole batch at a time. A full one needs about 20 MB for
// less than a second, so a few at once could use up the container's memory.
func (s *Service) inTurn(handler staffHandler) staffHandler {
	return func(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
		select {
		case s.turn <- struct{}{}:
		case <-r.Context().Done():
			return r.Context().Err()
		}
		defer func() { <-s.turn }()
		return handler(w, r, staff)
	}
}

type productStock struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Counts counts `json:"counts"`
}

type counts struct {
	Total       int64 `json:"total"`
	Available   int64 `json:"available"`
	Test        int64 `json:"test"`
	Reserved    int64 `json:"reserved"`
	Sold        int64 `json:"sold"`
	Quarantined int64 `json:"quarantined"`
	Void        int64 `json:"void"`
	Replaced    int64 `json:"replaced"`
	Refunded    int64 `json:"refunded"`
}

type batch struct {
	ID               string     `json:"id"`
	Product          product    `json:"product"`
	VendorName       string     `json:"vendorName"`
	VendorReference  string     `json:"vendorReference"`
	AcquisitionDate  string     `json:"acquisitionDate"`
	UnitCost         int64      `json:"unitAcquisitionCostMinor"`
	Currency         string     `json:"currency"`
	SourceRowCount   int32      `json:"sourceRowCount"`
	AcceptedRowCount int32      `json:"acceptedRowCount"`
	ImportedAt       time.Time  `json:"importedAt"`
	IsTest           bool       `json:"isTest"`
	RemovedAt        *time.Time `json:"removedAt"`
	Uploader         *uploader  `json:"uploader"`
}

type product struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type uploader struct {
	DisplayName string `json:"displayName"`
}

func toBatch(row inventorydb.ListBatchesRow) batch {
	result := batch{
		row.ID, product{row.ProductID, row.ProductCode, row.ProductName}, row.VendorName, row.VendorReference,
		row.AcquisitionDate, row.UnitAcquisitionCostMinor, row.Currency,
		row.SourceRowCount, row.AcceptedRowCount, row.ImportedAt, row.IsTest, row.RemovedAt, nil,
	}
	if row.Uploader != nil {
		result.Uploader = &uploader{*row.Uploader}
	}
	return result
}

func (s *Service) overview(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	stock, err := s.queries.ListStock(r.Context())
	if err != nil {
		return err
	}
	batches, err := s.queries.ListBatches(r.Context(), nil)
	if err != nil {
		return err
	}
	var body struct {
		Products []productStock `json:"products"`
		Batches  []batch        `json:"batches"`
	}
	for _, p := range stock {
		body.Products = append(body.Products, productStock{p.ID, p.Code, p.Name, p.Status, counts{
			p.Total, p.Available, p.Test, p.Reserved, p.Sold, p.Quarantined, p.Void, p.Replaced, p.Refunded,
		}})
	}
	for _, row := range batches {
		body.Batches = append(body.Batches, toBatch(row))
	}
	return httpx.JSON(w, http.StatusOK, body)
}

func (s *Service) batch(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	id, err := httpx.PathID(r, "batchId")
	if err != nil {
		return err
	}
	found, err := s.queries.ListBatches(r.Context(), &id)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return httpx.NotFound("Inventory batch not found")
	}
	vouchers, err := s.queries.ListBatchVouchers(r.Context(), id)
	if err != nil {
		return err
	}
	agents, err := s.queries.ListBatchAgents(r.Context(), id)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, struct {
		batch
		TestAgents []inventorydb.ListBatchAgentsRow   `json:"testAgents"`
		Vouchers   []inventorydb.ListBatchVouchersRow `json:"vouchers"`
	}{toBatch(found[0]), agents, vouchers})
}
