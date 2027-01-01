package orders

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api/internal/contacts"
	"github.com/divquan/doraf/apps/api/internal/inventory"
	"github.com/divquan/doraf/apps/api/internal/operations"
	"github.com/divquan/doraf/apps/api/internal/orders/ordersdb"
	"github.com/divquan/doraf/apps/api/internal/platform/db"
	"github.com/divquan/doraf/apps/api/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api/internal/platform/phone"
	"github.com/divquan/doraf/apps/api/internal/pricing"
)

const (
	priceValid = 15 * time.Minute
	// Vouchers stay reserved for as long as the buyer has to authorize a payment.
	authorizationTime = 3 * time.Minute
	// After that, the buyer can still see the vouchers for this long.
	accessTime  = 15 * time.Minute
	maxPayments = 3
)

const accessExpired = "This checkout session has expired"

var (
	errNoShop  = httpx.NotFound("Sales channel not found")
	errNoOrder = httpx.NotFound("Order not found")
	errNotSold = httpx.Conflict("This checker is not available")
	errNoStock = httpx.Conflict("The requested quantity is not available right now")

	shopIdentifier = regexp.MustCompile(`^[A-Za-z0-9-]{1,80}$`)
	emailAddress   = regexp.MustCompile("^[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]{1,64}@([A-Za-z0-9-]+\\.)+[A-Za-z]{2,}$")
)

type purchase struct {
	ProductID string  `json:"productId"`
	Quantity  int64   `json:"quantity"`
	Phone     string  `json:"deliveryPhone"`
	Email     *string `json:"deliveryEmail"`
}

type purchaseBody struct {
	purchase
	phoneAgain string
	emailAgain *string
}

func readPurchase(f *httpx.Fields) purchaseBody {
	isEmail := httpx.Check("must be an email", func(value string) bool {
		return len(value) <= 254 && emailAddress.MatchString(strings.TrimSpace(value))
	})
	return purchaseBody{
		purchase: purchase{
			f.ID("productId"), f.WholeBetween("quantity", 1, 5),
			f.Text("deliveryPhone", httpx.Length(9, 24)), f.OptionalText("deliveryEmail", isEmail),
		},
		phoneAgain: f.Text("deliveryPhoneConfirmation", httpx.Length(9, 24)),
		emailAgain: f.OptionalText("deliveryEmailConfirmation", isEmail),
	}
}

// check returns the purchase with contacts written in one way.
func (b purchaseBody) check() (purchase, error) {
	number, ok := phone.Parse(b.Phone)
	again, okAgain := phone.Parse(b.phoneAgain)
	switch {
	case !ok || !okAgain:
		return purchase{}, httpx.BadRequest("Enter a valid Ghana phone number")
	case number != again:
		return purchase{}, httpx.BadRequest("Delivery phone numbers must match")
	case b.Email == nil && b.emailAgain != nil:
		return purchase{}, httpx.BadRequest("Delivery email is required when confirming an email address")
	}
	result := purchase{b.ProductID, b.Quantity, number, nil}
	if b.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*b.Email))
		if b.emailAgain == nil || email != strings.ToLower(strings.TrimSpace(*b.emailAgain)) {
			return purchase{}, httpx.BadRequest("Delivery email addresses must match")
		}
		result.Email = &email
	}
	return result, nil
}

func (s *Service) checkout(w http.ResponseWriter, r *http.Request) error {
	body, err := httpx.Body(r, readPurchase)
	if err != nil {
		return err
	}
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	identifier := r.PathValue("webSalesId")
	shop, err := s.findShop(r.Context(), identifier)
	if err != nil {
		return err
	}
	buying, err := body.check()
	if err != nil {
		return err
	}
	ctx := r.Context()
	request := operations.Request{
		Scope: "checkout:web:" + identifier, Key: key, Operation: "CREATE_WEB_ORDER", Content: buying,
	}
	placed, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (placed placedOrder, err error) {
		earlier, err := operations.Once(ctx, tx, request)
		if err != nil {
			return placed, err
		}
		if earlier != "" {
			placed.reference, err = s.queries.WithTx(tx).GetReference(ctx, earlier)
			return placed, err
		}
		return s.place(ctx, tx, shop, buying, request)
	})
	if err != nil {
		return stockError(err)
	}
	return s.answerCheckout(ctx, w, identifier, placed)
}

// placedOrder has no payment when an earlier request already placed the order.
type placedOrder struct {
	reference string
	payment   *startable
}

func (s *Service) findShop(ctx context.Context, identifier string) (ordersdb.FindShopRow, error) {
	if !shopIdentifier.MatchString(identifier) {
		return ordersdb.FindShopRow{}, errNoShop
	}
	shop, err := s.queries.FindShop(ctx, identifier)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNoShop
	}
	return shop, err
}

func (s *Service) place(
	ctx context.Context, tx pgx.Tx, shop ordersdb.FindShopRow, buying purchase, request operations.Request,
) (none placedOrder, err error) {
	price, err := pricing.ForSale(ctx, tx, shop.ID, buying.ProductID)
	switch {
	case err != nil:
		return none, err
	case price == nil || price.Pricing.RetailPriceMinor == nil || price.Product.Status != "ACTIVE":
		return none, errNotSold
	case *price.Pricing.RetailPriceMinor < price.Pricing.BasePriceMinor:
		return none, httpx.Conflict("This checker price is unavailable")
	}
	quantity, base, retail := buying.Quantity, price.Pricing.BasePriceMinor, *price.Pricing.RetailPriceMinor

	order := ordersdb.CreateOrderParams{
		ID: uuid.NewV4().String(), PublicReference: newReference("DRF-", 12),
		TenantID: shop.TenantID, AgentID: shop.ID, ChannelIDSnapshot: shop.Channel,
		ProductID: buying.ProductID, Quantity: int32(quantity),
		BaseTotalMinor: base * quantity, RetailTotalMinor: retail * quantity,
		AgentProfitTotalMinor:  (retail - base) * quantity,
		ContactEncryptionKeyID: contacts.KeyID, ContactFormatVersion: contacts.FormatVersion,
		PriceSeconds: priceValid.Seconds(),
	}
	to, err := contacts.Protect(s.settings.Keys, contacts.DeliveryPhone, buying.Phone)
	if err != nil {
		return none, err
	}
	order.DeliveryPhoneCiphertext, order.DeliveryPhoneFingerprint = to.Ciphertext, to.Fingerprint
	order.DeliveryPhoneMask = *to.Mask
	if buying.Email != nil {
		to, err := contacts.Protect(s.settings.Keys, contacts.DeliveryEmail, *buying.Email)
		if err != nil {
			return none, err
		}
		order.DeliveryEmailCiphertext, order.DeliveryEmailFingerprint = to.Ciphertext, to.Fingerprint
		order.DeliveryEmailMask = to.Mask
	}
	payerEmail := buying.Phone + "@" + s.settings.Paystack.GuestEmailDomain
	payer, err := contacts.Protect(s.settings.Keys, contacts.PaymentEmail, payerEmail)
	if err != nil {
		return none, err
	}
	vouchers, err := s.take(ctx, tx, buying.ProductID, shop.ID, order.Quantity)
	if err != nil {
		return none, err
	}

	batch := db.NewBatch(tx)
	queries := ordersdb.New(batch)
	err = errors.Join(
		queries.CreateOrder(ctx, order),
		queries.CreateItems(ctx, ordersdb.CreateItemsParams{
			OrderID: order.ID, ProductID: order.ProductID, BasePriceMinor: base, RetailPriceMinor: retail,
			Quantity: order.Quantity,
		}),
	)
	if err != nil {
		return none, err
	}
	reference, err := addAttempt(ctx, batch, newAttempt{
		orderID: order.ID, number: 1, amount: order.RetailTotalMinor,
		emailCiphertext: payer.Ciphertext, emailMask: *payer.Mask,
		productID: order.ProductID, vouchers: vouchers,
	})
	if err != nil {
		return none, err
	}
	if err := errors.Join(operations.Done(ctx, batch, request, order.ID), batch.Send(ctx)); err != nil {
		return none, err
	}
	return placedOrder{order.PublicReference, &startable{reference, payerEmail, "GHS", order.RetailTotalMinor}}, nil
}

type newAttempt struct {
	orderID         string
	number          int32
	amount          int64
	emailCiphertext []byte
	emailMask       string
	productID       string
	vouchers        []string
}

// addAttempt adds a payment with the vouchers it reserves, and returns the
// payment's reference.
func addAttempt(ctx context.Context, batch *db.Batch, attempt newAttempt) (string, error) {
	id, reference := uuid.NewV4().String(), newReference("DASHCHECKER-", 18)
	return reference, errors.Join(
		ordersdb.New(batch).CreateAttempt(ctx, ordersdb.CreateAttemptParams{
			ID: id, OrderID: attempt.orderID, AttemptNumber: attempt.number, ProviderReference: reference,
			SyntheticEmailCiphertext: attempt.emailCiphertext, SyntheticEmailMask: attempt.emailMask,
			ExpectedAmountMinor: attempt.amount, AuthorizationSeconds: authorizationTime.Seconds(),
			LeaseSeconds: startLease.Seconds(),
		}),
		inventory.Reserve(ctx, batch, inventory.Reservation{
			ID: uuid.NewV4().String(), OrderID: attempt.orderID, AttemptID: id, ProductID: attempt.productID,
			For: authorizationTime, Vouchers: attempt.vouchers,
		}),
	)
}

func newReference(prefix string, bytes int) string {
	random := make([]byte, bytes)
	rand.Read(random)
	return prefix + hex.EncodeToString(random)
}

// take gets vouchers that the agent can sell. When that runs out, it first puts back the
// ones held for payments that never opened.
func (s *Service) take(
	ctx context.Context, tx pgx.Tx, productID, agentID string, quantity int32,
) ([]string, error) {
	vouchers, err := inventory.Take(ctx, tx, productID, agentID, quantity)
	if !errors.Is(err, inventory.ErrShort) {
		return vouchers, err
	}
	abandoned, abandonErr := s.queries.WithTx(tx).AbandonUnstartedAttempts(ctx, productID)
	if abandonErr != nil || len(abandoned) == 0 {
		return nil, cmp.Or(abandonErr, err)
	}
	for _, id := range abandoned {
		if err := inventory.Release(ctx, tx, id, "RESERVATION_RELEASED", "RESERVATION_EXPIRY"); err != nil {
			return nil, err
		}
	}
	return inventory.Take(ctx, tx, productID, agentID, quantity)
}

func stockError(err error) error {
	if errors.Is(err, inventory.ErrShort) || errors.Is(err, db.ErrBusy) {
		return errNoStock
	}
	return err
}

// retry opens another payment for an order whose last one failed.
func (s *Service) retry(w http.ResponseWriter, r *http.Request) error {
	key, err := httpx.IdempotencyKey(r)
	if err != nil {
		return err
	}
	identifier, reference := r.PathValue("webSalesId"), strings.TrimSpace(r.PathValue("orderReference"))
	if !s.hasAccess(r, reference) {
		return httpx.Forbidden(accessExpired)
	}
	ctx := r.Context()
	if _, err := s.findShop(ctx, identifier); err != nil {
		return err
	}
	order, err := s.findOrder(ctx, identifier, reference)
	if err != nil {
		return err
	}
	request := operations.Request{
		Scope: "checkout:web:" + identifier + ":retry:" + reference, Key: key,
		Operation: "RETRY_WEB_ORDER", Content: reference,
	}
	placed, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none placedOrder, err error) {
		if earlier, err := operations.Once(ctx, tx, request); err != nil || earlier != "" {
			return placedOrder{reference: reference}, err
		}
		payment, err := s.addPayment(ctx, tx, order.ID, request)
		return placedOrder{reference, payment}, err
	})
	if err != nil {
		return stockError(err)
	}
	return s.answerCheckout(ctx, w, identifier, placed)
}

func (s *Service) addPayment(
	ctx context.Context, tx pgx.Tx, orderID string, request operations.Request,
) (*startable, error) {
	queries := s.queries.WithTx(tx)
	order, err := queries.LockOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	latest, err := queries.LatestAttempt(ctx, orderID)
	switch {
	case err != nil:
		return nil, err
	case order.PaymentState != "UNPAID":
		return nil, httpx.Conflict("This order has already been paid")
	case order.PriceExpired:
		return nil, httpx.Conflict("This order price has expired. Please start a new checkout.")
	case latest.State != "FAILED" && latest.State != "ABANDONED":
		return nil, httpx.Conflict("Finish or wait for the current payment attempt before retrying")
	case latest.AttemptNumber >= maxPayments:
		return nil, httpx.Conflict("The maximum number of payment attempts has been reached")
	}
	email, err := contacts.Read(s.settings.Keys, contacts.PaymentEmail, latest.SyntheticEmailCiphertext)
	if err != nil {
		return nil, err
	}
	vouchers, err := s.take(ctx, tx, order.ProductID, order.AgentID, order.Quantity)
	if err != nil {
		return nil, err
	}
	batch := db.NewBatch(tx)
	reference, err := addAttempt(ctx, batch, newAttempt{
		orderID: orderID, number: latest.AttemptNumber + 1, amount: order.RetailTotalMinor,
		emailCiphertext: latest.SyntheticEmailCiphertext, emailMask: latest.SyntheticEmailMask,
		productID: order.ProductID, vouchers: vouchers,
	})
	if err != nil {
		return nil, err
	}
	if err := errors.Join(operations.Done(ctx, batch, request, orderID), batch.Send(ctx)); err != nil {
		return nil, err
	}
	return &startable{reference, email, latest.Currency, order.RetailTotalMinor}, nil
}

type checkoutAnswer struct {
	OrderReference    string    `json:"orderReference"`
	ProductName       string    `json:"productName"`
	Quantity          int32     `json:"quantity"`
	Currency          string    `json:"currency"`
	Total             int64     `json:"totalMinor"`
	DeliveryPhoneMask string    `json:"deliveryPhoneMask"`
	DeliveryEmailMask *string   `json:"deliveryEmailMask"`
	PriceExpiresAt    time.Time `json:"priceExpiresAt"`
	Payment           payment   `json:"payment"`
	AccessToken       string    `json:"checkoutAccessToken"`
	AccessExpiresAt   time.Time `json:"checkoutAccessExpiresAt"`
	Replayed          bool      `json:"replayed"`
}

// answerCheckout opens the payment, if this request added one, and describes
// the order. The order stands even when Paystack fails; the buyer can retry.
func (s *Service) answerCheckout(ctx context.Context, w http.ResponseWriter, shop string, placed placedOrder) error {
	if placed.payment != nil {
		// Finish this even if the buyer leaves, so the outcome is known.
		if err := s.start(context.WithoutCancel(ctx), *placed.payment); err != nil {
			return err
		}
	}
	order, err := s.findOrder(ctx, shop, placed.reference)
	if err != nil {
		return err
	}
	accessExpiresAt := order.AuthorizationExpiresAt.Add(accessTime)
	token, err := s.grantAccess(order.PublicReference, accessExpiresAt)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, checkoutAnswer{
		order.PublicReference, order.ProductName, order.Quantity, order.Currency, order.RetailTotalMinor,
		order.DeliveryPhoneMask, order.DeliveryEmailMask, order.PriceExpiresAt, newPayment(order),
		token, accessExpiresAt, placed.payment == nil,
	})
}

// newPayment tells the buyer what to do next.
func newPayment(order ordersdb.FindOrderRow) payment {
	result := describePayment(order, true)
	if result.AccessCode != "" {
		return result
	}
	result.ProviderStatus = nil
	switch result.State {
	case "CREATED":
		result.State = "RECONCILING"
		result.explain("Payment setup is already in progress. Please wait a moment and refresh.")
	case "RECONCILING":
		result.explain("Paystack checkout could not be confirmed. Please refresh the page before trying again.")
	case "FAILED":
		result.explain("Paystack rejected payment setup. Please confirm your details and try again.")
	default:
		result.explain("Paystack checkout is no longer available")
	}
	return result
}
