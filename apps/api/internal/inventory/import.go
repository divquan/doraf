package inventory

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api/internal/identity"
	"github.com/divquan/doraf/apps/api/internal/inventory/inventorydb"
	"github.com/divquan/doraf/apps/api/internal/operations"
	"github.com/divquan/doraf/apps/api/internal/platform/db"
	"github.com/divquan/doraf/apps/api/internal/platform/httpx"
)

// The two limits on an import, which keep its memory small. This many vouchers
// fit in the body unless their serial numbers are unusually long.
const (
	maxVouchers   = 10_000
	maxImportBody = 1 << 20
)

type preview struct {
	Valid    bool         `json:"valid"`
	Rows     int          `json:"sourceRowCount"`
	Accepted int          `json:"acceptedRowCount"`
	Problems []rowProblem `json:"errors"`
}

// rowProblem counts rows as a spreadsheet with a header does, so the first
// voucher is in row 2.
type rowProblem struct {
	Row     int    `json:"rowNumber"`
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func readVouchers(f *httpx.Fields) []Voucher {
	return httpx.List(f, "entries", maxVouchers, func(f *httpx.Fields) Voucher {
		return Voucher{
			strings.TrimSpace(f.Text("serialNumber", httpx.MaxLength(128))),
			strings.TrimSpace(f.Text("pin", httpx.MaxLength(64))),
		}
	})
}

func (s *Service) preview(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	type request struct {
		productID string
		vouchers  []Voucher
	}
	body, err := httpx.Body(r, func(f *httpx.Fields) request {
		return request{f.ID("productId"), readVouchers(f)}
	})
	if err != nil {
		return err
	}
	result, err := s.check(r.Context(), body.productID, body.vouchers)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, result)
}

// check finds everything wrong with a batch.
func (s *Service) check(ctx context.Context, productID string, vouchers []Voucher) (none preview, err error) {
	exists, err := s.queries.ProductExists(ctx, productID)
	if err != nil {
		return none, err
	}
	if !exists {
		return none, refusal(http.StatusNotFound, "INVENTORY_PRODUCT_NOT_FOUND",
			"Inventory product "+productID+" was not found", nil)
	}
	problems := checkRows(vouchers)
	bad := map[int]bool{}
	for _, problem := range problems {
		bad[problem.Row] = true
	}
	known, err := s.alreadyInStock(ctx, vouchers, bad)
	if err != nil {
		return none, err
	}
	for _, problem := range known {
		bad[problem.Row] = true
	}
	problems = append(problems, known...)
	slices.SortStableFunc(problems, func(a, b rowProblem) int {
		return cmp.Or(cmp.Compare(a.Row, b.Row), cmp.Compare(a.Field, b.Field))
	})
	return preview{len(problems) == 0, len(vouchers), len(vouchers) - len(bad), problems}, nil
}

var (
	serialNumber = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)
	pinNumber    = regexp.MustCompile(`^[0-9]{12}$`)
)

// checkRows finds what is wrong with the batch on its own.
func checkRows(vouchers []Voucher) []rowProblem {
	var problems []rowProblem
	serials, pins := map[string]int{}, map[string]int{}
	for index, voucher := range vouchers {
		row := index + 2
		fail := func(field, code, message string) {
			problems = append(problems, rowProblem{row, field, code, message})
		}
		serial := strings.ToUpper(voucher.SerialNumber)
		switch earlier := serials[serial]; {
		case serial == "":
			fail("serial_number", "MISSING_SERIAL", "Serial number is required.")
		case !serialNumber.MatchString(voucher.SerialNumber):
			fail("serial_number", "INVALID_SERIAL", "Serial number must contain 1 to 64 letters and digits.")
		case earlier > 0:
			fail("serial_number", "DUPLICATE_SERIAL_IN_FILE",
				fmt.Sprintf("Serial number duplicates row %d.", earlier))
		default:
			serials[serial] = row
		}
		switch earlier := pins[voucher.PIN]; {
		case voucher.PIN == "":
			fail("pin", "MISSING_PIN", "PIN is required.")
		case !pinNumber.MatchString(voucher.PIN):
			fail("pin", "INVALID_PIN", "PIN must contain exactly 12 digits.")
		case earlier > 0:
			fail("pin", "DUPLICATE_PIN_IN_FILE", fmt.Sprintf("PIN duplicates row %d.", earlier))
		default:
			pins[voucher.PIN] = row
		}
	}
	return problems
}

// alreadyInStock finds vouchers imported before, among the rows that are not
// bad already.
func (s *Service) alreadyInStock(
	ctx context.Context, vouchers []Voucher, bad map[int]bool,
) ([]rowProblem, error) {
	serials, pins := map[string]int{}, map[string]int{}
	var search inventorydb.FindVouchersParams
	for index, voucher := range vouchers {
		row := index + 2
		if bad[row] {
			continue
		}
		serial, pin := serialFingerprint(s.keys, voucher.SerialNumber), pinFingerprint(s.keys, voucher.PIN)
		serials[string(serial)], pins[string(pin)] = row, row
		search.Serials, search.Pins = append(search.Serials, serial), append(search.Pins, pin)
	}
	if len(search.Serials) == 0 {
		return nil, nil
	}
	matches, err := s.queries.FindVouchers(ctx, search)
	if err != nil {
		return nil, err
	}
	var problems []rowProblem
	for _, match := range matches {
		if row := serials[string(match.SerialFingerprint)]; row > 0 {
			problems = append(problems, rowProblem{row, "serial_number", "SERIAL_ALREADY_EXISTS",
				"Serial number already exists in inventory."})
		}
		if row := pins[string(match.PinFingerprint)]; row > 0 {
			problems = append(problems, rowProblem{row, "pin", "PIN_ALREADY_EXISTS",
				"PIN already exists in inventory."})
		}
	}
	return problems, nil
}

type newBatch struct {
	productID, vendorName, vendorReference, acquired string
	unitCost                                         int64
	reason                                           string
	testAgentIDs                                     []string // none for real stock
	vouchers                                         []Voucher
}

var (
	dateShape = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	digits    = regexp.MustCompile(`^\d+$`)
)

func readBatch(f *httpx.Fields) newBatch {
	name := func(field string) string {
		return strings.TrimSpace(f.Text(field, httpx.NotBlank(), httpx.Length(1, 160)))
	}
	batch := newBatch{
		productID: f.ID("productId"), vendorName: name("vendorName"), vendorReference: name("vendorReference"),
		acquired: f.Formatted("acquisitionDate",
			httpx.Check("must use YYYY-MM-DD", dateShape.MatchString),
			httpx.Check("must be a valid ISO 8601 date string", func(value string) bool {
				date, err := time.Parse(time.DateOnly, value)
				return err == nil && date.Year() > 0
			})),
	}
	cost := f.Formatted("unitAcquisitionCostMinor",
		httpx.Check("must be a non-negative integer string", digits.MatchString), httpx.MaxLength(18))
	batch.unitCost, _ = strconv.ParseInt(cost, 10, 64) // The rules made sure that it fits.
	batch.reason = identity.Reason(f)
	batch.testAgentIDs = f.OptionalIDs("testAgentIds", maxTestAgents)
	batch.vouchers = readVouchers(f)
	return batch
}

type imported struct {
	BatchID  string `json:"batchId"`
	Vouchers int    `json:"importedVoucherCount"`
}

// add stocks a whole batch, or nothing if any voucher in it is bad.
func (s *Service) add(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	batch, err := httpx.Body(r, readBatch)
	if err != nil {
		return err
	}
	ctx := r.Context()
	checked, err := s.check(ctx, batch.productID, batch.vouchers)
	if err != nil {
		return err
	}
	if !checked.Valid {
		return refusal(http.StatusBadRequest, "INVENTORY_IMPORT_INVALID",
			"Inventory entries failed validation", checked.Problems)
	}

	batchID := uuid.NewV4().String()
	dataKey, encryptedKey, err := newDataKey(s.keys)
	if err != nil {
		return err
	}
	defer clear(dataKey)
	now := time.Now()
	rows := make([]inventorydb.InsertVouchersParams, len(batch.vouchers))
	for index, voucher := range batch.vouchers {
		row, err := protect(s.keys, dataKey, uuid.NewV4().String(), batchID, batch.productID, voucher)
		if err != nil {
			return err
		}
		row.UpdatedAt = now
		rows[index] = row
	}

	_, err = db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		queries := s.queries.WithTx(tx)
		err = queries.InsertBatch(ctx, inventorydb.InsertBatchParams{
			ID: batchID, ProductID: batch.productID, VendorName: batch.vendorName,
			VendorReference: batch.vendorReference, AcquisitionDate: batch.acquired,
			UnitAcquisitionCostMinor: batch.unitCost, VoucherCount: int32(len(rows)),
			EncryptedDataKey: encryptedKey, KeyVersion: keyVersion, CryptoVersion: cryptoVersion,
			UploadedByActorID: staff.ID, IsTest: batch.testAgentIDs != nil,
		})
		if err != nil {
			return none, err
		}
		if _, err := queries.InsertVouchers(ctx, rows); err != nil {
			return none, err
		}
		if err := queries.RecordImport(ctx, batchID); err != nil {
			return none, err
		}
		metadata := map[string]any{"productId": batch.productID, "importedVoucherCount": len(rows)}
		if batch.testAgentIDs != nil {
			metadata["testAgentIds"] = batch.testAgentIDs
			if err := selectAgents(ctx, queries, batchID, batch.testAgentIDs); err != nil {
				return none, err
			}
		}
		return none, operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
			Action: "INVENTORY_BATCH_IMPORTED", EntityType: "INVENTORY_BATCH",
			EntityID: batchID, Reason: batch.reason, Metadata: metadata,
		})
	})
	if db.Violates(err, "voucher_serial_fingerprint_key") || db.Violates(err, "voucher_pin_fingerprint_key") {
		return refusal(http.StatusConflict, "INVENTORY_DUPLICATE_CONFLICT",
			"A voucher serial number or PIN was imported concurrently", nil)
	} else if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, imported{batchID, len(rows)})
}

// refusal has the shape the inventory form reads.
func refusal(status int, code, message string, problems []rowProblem) *httpx.Error {
	return &httpx.Error{Status: status, Message: message, Body: struct {
		Code     string       `json:"code"`
		Message  string       `json:"message"`
		Problems []rowProblem `json:"errors,omitempty"`
	}{code, message, problems}}
}
