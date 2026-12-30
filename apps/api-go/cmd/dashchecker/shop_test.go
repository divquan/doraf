package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/agents"
	"github.com/divquan/doraf/apps/api-go/internal/catalog"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/dbtest"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

// The test binary can also be the API, so that a test can kill it.
func TestMain(m *testing.M) {
	if os.Getenv("TEST_AS_API") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

const paystackKey = "sk_live_test"

// shop is one agent who sells one product, in a new database.
type shop struct {
	t          *testing.T
	pool       *pgxpool.Pool
	app        *app
	settings   map[string]string
	call       func(method, path, body string, header http.Header) (int, map[string]any)
	paystack   *fakePaystack
	hubtel     *fakeHubtel
	logs       *lockedBuffer
	productID  string
	agentID    string
	staffToken string
	agentToken string
	path       string // of its orders
	serials    atomic.Int64
	buyers     atomic.Int64
}

func newShop(t *testing.T, stock int) *shop {
	t.Helper()
	s := &shop{t: t, pool: dbtest.Migrated(t), paystack: newFakePaystack(t), hubtel: newFakeHubtel(t), logs: &lockedBuffer{}}
	keys := map[string]string{}
	for index, name := range []string{
		"VOUCHER_MASTER_KEY", "VOUCHER_FINGERPRINT_KEY", "SESSION_FINGERPRINT_KEY",
		"INTERNAL_ENROLLMENT_FINGERPRINT_KEY", "AGENT_PHONE_ENCRYPTION_KEY", "AGENT_PHONE_FINGERPRINT_KEY",
		"OTP_FINGERPRINT_KEY", "ORDER_CONTACT_ENCRYPTION_KEY", "ORDER_CONTACT_FINGERPRINT_KEY",
	} {
		keys[name+"_BASE64"] = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{byte(index + 1)}, 32))
	}
	encoded, err := json.Marshal(keys)
	s.must(err)
	s.settings = map[string]string{
		"APP_ENV": "production", "DATABASE_URL": s.pool.Config().ConnString(),
		"DASHCHECKER_CRYPTO_KEYS_JSON": string(encoded),
		"DASHCHECKER_STOREFRONT_URL":   "https://shop.example.com",
		"DASHCHECKER_WEB_APP_SECRET":   strings.Repeat("s", 32),
		"PAYSTACK_MODE":                "live", "PAYSTACK_SECRET_KEY": paystackKey,
		"PAYSTACK_GUEST_EMAIL_DOMAIN": "guests.example.com", "PAYSTACK_BASE_URL": s.paystack.url,
		"HUBTEL_CLIENT_ID": "id", "HUBTEL_CLIENT_SECRET": "secret", "HUBTEL_SENDER_ID": "Shop",
		"HUBTEL_BASE_URL": s.hubtel.url, "INTERNAL_AUTH_RP_NAME": "Shop",
		"INTERNAL_AUTH_RP_ID": "example.com", "INTERNAL_AUTH_ORIGIN": "https://admin.example.com",
	}
	settings, err := config.Load(func(name string) string { return s.settings[name] })
	s.must(err)
	s.app = newApp(s.pool, settings, slog.New(slog.NewTextHandler(s.logs, nil)))
	router := s.app.router()
	s.call = func(method, path, body string, header http.Header) (int, map[string]any) {
		r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		maps.Copy(r.Header, header)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var answer map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &answer)
		return w.Code, answer
	}

	s.must(catalog.Seed(t.Context(), s.pool))
	s.productID = one[string](s, "UPDATE product SET status = 'ACTIVE' WHERE code = 'BECE' RETURNING id")
	phone, err := agents.ProtectPhone(settings.Keys, "0241234567")
	s.must(err)
	s.agentID = one[string](s, `WITH tenant AS (INSERT INTO agent_tenant DEFAULT VALUES RETURNING id)
		INSERT INTO agent (tenant_id, name, phone_ciphertext, phone_fingerprint, phone_mask, encryption_key_id, updated_at)
		SELECT id, 'Ama', $1, $2, $3, $4, now() FROM tenant RETURNING id`,
		phone.Ciphertext, phone.Fingerprint, phone.Mask, phone.KeyID)
	s.path = "/v1/sales-channels/web/" + one[string](s, "SELECT web_sales_id FROM agent") + "/orders"
	s.do(`INSERT INTO product_pricing_policy (product_id, base_price_minor, maximum_retail_price_minor, effective_from, reason, updated_at)
		VALUES ($1, 1000, 2000, now() - interval '1 day', 'Test', now())`, s.productID)
	s.do(`INSERT INTO agent_product_price (agent_id, product_id, retail_price_minor, updated_at)
		VALUES ($1, $2, 1500, now())`, s.agentID, s.productID)
	s.staffToken = seal.Token()
	s.do(`WITH staff AS (INSERT INTO internal_user (display_name, role, updated_at)
			VALUES ('Admin', 'ADMINISTRATOR', now()) RETURNING id)
		INSERT INTO session (internal_user_id, token_fingerprint, authentication_strength, authenticated_at, step_up_at, expires_at)
		SELECT id, $1, 'PHISHING_RESISTANT', now(), now(), now() + interval '1 day' FROM staff`,
		seal.Fingerprint(settings.Keys.SessionFingerprint, "dashchecker:session:v1", s.staffToken))
	s.agentToken = seal.Token()
	s.do(`INSERT INTO session (agent_id, token_fingerprint, authentication_strength, authenticated_at, expires_at)
		VALUES ($1, $2, 'OTP', now(), now() + interval '1 day')`, s.agentID,
		seal.Fingerprint(settings.Keys.SessionFingerprint, "dashchecker:session:v1", s.agentToken))
	if stock > 0 {
		s.restock(stock)
	}
	return s
}

func (s *shop) must(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *shop) do(statement string, arguments ...any) {
	s.t.Helper()
	_, err := s.pool.Exec(s.t.Context(), statement, arguments...)
	s.must(err)
}

func one[T any](s *shop, query string, arguments ...any) (value T) {
	s.t.Helper()
	s.must(s.pool.QueryRow(s.t.Context(), query, arguments...).Scan(&value))
	return value
}

func (s *shop) restock(count int) {
	s.t.Helper()
	var entries []map[string]string
	for range count {
		number := s.serials.Add(1)
		entries = append(entries, map[string]string{
			"serialNumber": fmt.Sprintf("SERIAL%06d", number), "pin": fmt.Sprintf("777%09d", number),
		})
	}
	body, err := json.Marshal(map[string]any{
		"productId": s.productID, "vendorName": "Vendor", "vendorReference": fmt.Sprint(s.serials.Load()),
		"acquisitionDate": "2026-01-01", "unitAcquisitionCostMinor": "800", "reason": "Test stock", "entries": entries,
	})
	s.must(err)
	status, answer := s.call("POST", "/v1/admin/inventory/imports", string(body),
		http.Header{"Authorization": {"Bearer " + s.staffToken}})
	if status != http.StatusCreated {
		s.t.Fatalf("import: %d %v", status, answer)
	}
}

// sale is an order as its buyer sees it.
type sale struct{ reference, payment, path, token string }

// from makes every buyer a different caller, so that no rate limit applies.
func (s *shop) from(header http.Header) http.Header {
	buyer := s.buyers.Add(1)
	result := http.Header{
		"X-Dashchecker-Web-App-Secret": {s.settings["DASHCHECKER_WEB_APP_SECRET"]},
		"X-Dashchecker-Caller-Address": {fmt.Sprintf("10.%d.%d.%d", buyer>>16&255, buyer>>8&255, buyer&255)},
	}
	maps.Copy(result, header)
	return result
}

func (s *shop) order(quantity int, key string) (int, map[string]any) {
	return s.call("POST", s.path, fmt.Sprintf(
		`{"productId":%q,"quantity":%d,"deliveryPhone":"0241234567","deliveryPhoneConfirmation":"0241234567"}`,
		s.productID, quantity), s.from(http.Header{"Idempotency-Key": {key}}))
}

func (s *shop) checkout(quantity int) sale {
	s.t.Helper()
	status, answer := s.order(quantity, seal.Token())
	if status != http.StatusCreated {
		s.t.Fatalf("checkout: %d %v", status, answer)
	}
	return s.read(answer)
}

func (s *shop) read(answer map[string]any) sale {
	reference := answer["orderReference"].(string)
	return sale{
		reference, answer["payment"].(map[string]any)["reference"].(string),
		s.path + "/" + reference, answer["checkoutAccessToken"].(string),
	}
}

func (s *shop) retry(order sale) sale {
	s.t.Helper()
	status, answer := s.call("POST", order.path+"/retry", "", s.from(http.Header{
		"X-Checkout-Token": {order.token}, "Idempotency-Key": {seal.Token()},
	}))
	if status != http.StatusCreated {
		s.t.Fatalf("retry: %d %v", status, answer)
	}
	return s.read(answer)
}

// webhook sends what Paystack would. Each call has another body.
func (s *shop) webhook(kind, reference, status string) int {
	body := fmt.Sprintf(`{"event":%q,"data":{"id":%d,"reference":%q,"status":%q,"amount":1,"currency":"GHS"}}`,
		kind, s.buyers.Add(1), reference, status)
	return s.send(body)
}

func (s *shop) send(body string) int {
	code, _ := s.call("POST", "/v1/payments/paystack/webhook", body, http.Header{"X-Paystack-Signature": {sign(body)}})
	return code
}

func sign(body string) string {
	hash := hmac.New(sha512.New, []byte(paystackKey))
	hash.Write([]byte(body))
	return hex.EncodeToString(hash.Sum(nil))
}

func (s *shop) pay(reference string) {
	s.t.Helper()
	s.paystack.set(reference, "success")
	if code := s.webhook("charge.success", reference, "success"); code != http.StatusOK {
		s.t.Fatalf("webhook: %d\n%s", code, s.logs)
	}
}

func (s *shop) fail(reference string) {
	s.t.Helper()
	s.paystack.set(reference, "failed")
	if code := s.webhook("charge.failed", reference, "failed"); code != http.StatusOK {
		s.t.Fatalf("webhook: %d\n%s", code, s.logs)
	}
}

// work does what is due in the outbox.
func (s *shop) work() {
	s.t.Helper()
	worker, err := s.app.newWorker()
	s.must(err)
	s.must(worker.RunDue(s.t.Context()))
}

// pass moves the clock forward for everything that waits.
func (s *shop) pass(time time.Duration) {
	s.t.Helper()
	_, err := s.pool.Exec(s.t.Context(), strings.ReplaceAll(`
		UPDATE outbox_event SET available_at = available_at - @, created_at = created_at - @, lease_until = lease_until - @;
		UPDATE delivery_message SET next_attempt_at = next_attempt_at - @;
		UPDATE inventory_reservation SET created_at = created_at - @, expires_at = expires_at - @;
		UPDATE payment_attempt SET created_at = created_at - @, authorization_expires_at = authorization_expires_at - @,
			next_reconciliation_at = next_reconciliation_at - @;
		UPDATE transfer_attempt SET created_at = created_at - @, updated_at = updated_at - @;
		UPDATE refund SET approved_at = approved_at - @, next_reconciliation_at = next_reconciliation_at - @;`,
		"@", fmt.Sprintf("interval '%d milliseconds'", time.Milliseconds())), pgx.QueryExecModeSimpleProtocol)
	s.must(err)
}

func (s *shop) state(order sale) string {
	s.t.Helper()
	return one[string](s, `SELECT payment_state || ' ' || fulfillment_state FROM "order" WHERE public_reference = $1`,
		order.reference)
}

// checkBooks finds money, vouchers, or messages that do not add up.
func (s *shop) checkBooks() {
	s.t.Helper()
	for problem, query := range map[string]string{
		"complete orders without their vouchers": `SELECT count(*) FROM "order" o WHERE fulfillment_state = 'COMPLETE'
			AND quantity <> (SELECT count(*) FROM order_item i JOIN voucher_allocation a ON a.order_item_id = i.id
				JOIN voucher v ON v.id = a.voucher_id WHERE i.order_id = o.id AND v.availability = 'SOLD')`,
		"complete orders without one credit": `SELECT count(*) FROM "order" o WHERE fulfillment_state = 'COMPLETE'
			AND (SELECT array_agg(amount_minor) FROM ledger_entry l WHERE l.order_id = o.id)
				IS DISTINCT FROM ARRAY[agent_profit_total_minor]`,
		"complete orders without their messages": `SELECT count(*) FROM "order" o WHERE fulfillment_state = 'COMPLETE'
			AND quantity <> (SELECT count(*) FROM delivery_message m WHERE m.order_id = o.id)`,
		"credits for orders that are not complete": `SELECT count(*) FROM ledger_entry l JOIN "order" o ON o.id = l.order_id
			WHERE fulfillment_state <> 'COMPLETE'`,
		"paid orders without an accepted payment": `SELECT count(*) FROM "order" o WHERE (payment_state <> 'UNPAID') <>
			(1 = (SELECT count(*) FROM payment_attempt a WHERE a.order_id = o.id AND a.state = 'SUCCESS'
				AND a.classification = 'ACCEPTED' AND a.id = o.accepted_payment_attempt_id))`,
		"payments that are neither accepted nor refunded": `SELECT count(*) FROM payment_attempt a WHERE state = 'SUCCESS'
			AND (classification = 'EXCESS') <> EXISTS (SELECT FROM refund r
				WHERE r.payment_attempt_id = a.id AND r.reason = 'EXCESS_PAYMENT')`,
		"orders that say they were refunded and were not, or the reverse": `SELECT count(*) FROM "order" o
			WHERE (payment_state = 'FULLY_REFUNDED' AND fulfillment_state = 'REFUNDED') <> EXISTS (SELECT FROM refund r
				WHERE r.order_id = o.id AND r.reason = 'UNFULFILLABLE_PAID_ORDER' AND r.state = 'SUCCESS')`,
		"wallets that owe more than they have": `SELECT count(*) FROM wallet_account w
			WHERE (SELECT COALESCE(sum(amount_minor), 0) FROM ledger_entry l WHERE l.wallet_account_id = w.id) <
				(SELECT COALESCE(sum(amount_minor), 0) FROM wallet_hold h WHERE h.wallet_account_id = w.id AND h.state = 'ACTIVE')`,
		"withdrawals whose hold does not fit their state": `SELECT count(*) FROM withdrawal w JOIN wallet_hold h ON h.withdrawal_id = w.id
			WHERE h.state <> ALL (CASE
				WHEN w.state IN ('REQUESTED', 'APPROVED', 'AWAITING_MANUAL_PAYMENT', 'SUBMITTED', 'PENDING', 'AWAITING_MERCHANT_OTP')
					THEN ARRAY['ACTIVE']::wallet_hold_state[]
				WHEN w.state = 'SUCCESS' THEN ARRAY['CONSUMED']::wallet_hold_state[]
				WHEN w.state = 'REVERSED' THEN ARRAY['CONSUMED', 'RELEASED']::wallet_hold_state[]
				ELSE ARRAY['RELEASED']::wallet_hold_state[] END)`,
		"withdrawals whose ledger does not fit their state": `SELECT count(*) FROM withdrawal w JOIN wallet_hold h ON h.withdrawal_id = w.id
			WHERE COALESCE((SELECT sum(amount_minor) FROM ledger_entry l WHERE l.source_id = w.id::text), 0) <> CASE
				WHEN w.state = 'SUCCESS' THEN -w.hold_amount_minor
				WHEN w.state = 'REVERSED' AND h.state = 'CONSUMED' THEN -w.fee_amount_minor
				ELSE 0 END`,
		"reserved vouchers that no reservation holds, or the reverse": `SELECT count(*) FROM voucher v
			WHERE (availability = 'RESERVED') <> EXISTS (SELECT FROM inventory_reservation_item i
				JOIN inventory_reservation r ON r.id = i.reservation_id WHERE i.voucher_id = v.id AND r.state = 'ACTIVE')`,
		"sold vouchers that nobody has": `SELECT count(*) FROM voucher v WHERE (availability = 'SOLD') <>
			EXISTS (SELECT FROM voucher_allocation a WHERE a.voucher_id = v.id)`,
		"reservations of finished payments": `SELECT count(*) FROM inventory_reservation r
			JOIN payment_attempt a ON a.id = r.payment_attempt_id
			WHERE r.state = 'ACTIVE' AND a.state IN ('SUCCESS', 'FAILED', 'ABANDONED')`,
	} {
		if count := one[int](s, query); count != 0 {
			s.t.Errorf("%d %s", count, problem)
		}
	}
}

func (s *shop) alerts(kind string) int {
	s.t.Helper()
	return one[int](s, "SELECT count(*) FROM outbox_event WHERE event_type = $1 AND state = 'DISPATCHED'", kind)
}

type fakeHubtel struct {
	url      string
	mutex    sync.Mutex
	messages []string
	answers  []int // statuses for the next messages; then 200
}

func newFakeHubtel(t *testing.T) *fakeHubtel {
	fake := &fakeHubtel{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	fake.url = server.URL
	return fake
}

func (h *fakeHubtel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	raw, _ := io.ReadAll(r.Body)
	h.messages = append(h.messages, string(raw))
	if len(h.answers) > 0 {
		w.WriteHeader(h.answers[0])
		h.answers = h.answers[1:]
	}
	_, _ = io.WriteString(w, `{"Status":0,"MessageId":"1"}`)
}

// about returns the messages for one order.
func (h *fakeHubtel) about(order sale) (messages []string) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	for _, message := range h.messages {
		if strings.Contains(message, order.reference) {
			messages = append(messages, message)
		}
	}
	return messages
}

type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.buffer.String()
}
