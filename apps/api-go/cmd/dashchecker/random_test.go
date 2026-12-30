package main

import (
	"math/rand/v2"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

// Buyers, agents, staff, Paystack, and time all act at random and at the same
// moment, and Paystack often fails. Whatever happens, the books are right.
//
// TEST_SEED repeats one run, as far as timing allows. TEST_ROUNDS makes it longer.
func TestTheBooksAreRightWhateverHappens(t *testing.T) {
	number := func(name string, fallback uint64) uint64 {
		if value, err := strconv.ParseUint(os.Getenv(name), 10, 64); err == nil {
			return value
		}
		return fallback
	}
	seed, rounds := number("TEST_SEED", rand.Uint64()), number("TEST_ROUNDS", 25)
	t.Logf("TEST_SEED=%d", seed)
	s := newShop(t, 40)
	s.payTo("RCP_1")
	s.earn(20_000)
	troubles := rand.New(rand.NewPCG(seed, 0))
	s.paystack.trouble = func() string {
		return []string{"", "", "", refused, lost, answered}[troubles.IntN(6)]
	}
	for round := range rounds {
		var together sync.WaitGroup
		for person := range uint64(6) {
			dice := rand.New(rand.NewPCG(seed, 1+round*100+person))
			together.Go(func() {
				for range 8 {
					s.actAtRandom(dice)
				}
			})
		}
		together.Wait()
		s.pass(time.Duration(rand.New(rand.NewPCG(seed, ^round)).IntN(40)) * time.Minute)
		s.checkBooks()
		if t.Failed() {
			t.Fatalf("after round %d", round)
		}
	}
	s.comeToRest()
	s.checkPayouts()
	happened := one[string](s, `SELECT string_agg(what || ': ' || count, ', ' ORDER BY what) FROM (
		SELECT what, count(*) FROM (
			SELECT 'withdrawal ' || state AS what FROM withdrawal
			UNION ALL SELECT 'refund ' || state FROM refund
			UNION ALL SELECT 'order ' || payment_state || ' ' || fulfillment_state FROM "order"
		) everything GROUP BY what
	) counts`)
	t.Log(happened)
	for _, expected := range []string{"withdrawal SUCCESS", "withdrawal FAILED", "refund SUCCESS", "order PAID COMPLETE"} {
		if !strings.Contains(happened, expected) {
			t.Errorf("there was no %s, so this run proves little", expected)
		}
	}
}

// anyOf returns one row of a query, or nothing.
func (s *shop) anyOf(query string) (id string) {
	_ = s.pool.QueryRow(s.t.Context(), query+" ORDER BY random() LIMIT 1").Scan(&id)
	return id
}

func (s *shop) actAtRandom(dice *rand.Rand) {
	ctx := s.t.Context()
	pick := func(choices ...string) string { return choices[dice.IntN(len(choices))] }
	decide := func(path string) {
		if status, answer := s.staff(path, `{"reason":"A reason"}`); status >= 500 {
			s.t.Errorf("%s: %d %v\n%s", path, status, answer, s.logs)
		}
	}
	switch dice.IntN(12) {
	case 0, 1: // A buyer orders, and perhaps tries again after a failure.
		status, answer := s.order(1+dice.IntN(3), "sometimes-the-same-"+strconv.Itoa(dice.IntN(300)))
		if status != http.StatusCreated || dice.IntN(2) == 0 {
			return
		}
		order := s.read(answer)
		s.webhook("charge.failed", order.payment, "failed")
		s.call("POST", order.path+"/retry", "", s.from(http.Header{
			"X-Checkout-Token": {order.token}, "Idempotency-Key": {seal.Token()},
		}))
	case 2, 3: // Money arrives, sometimes for a payment that was given up.
		payment := s.anyOf("SELECT provider_reference FROM payment_attempt WHERE provider_access_code IS NOT NULL")
		if payment == "" {
			return
		}
		status := pick("success", "success", "failed", "abandoned")
		s.paystack.change(func() {
			if known := s.paystack.payments[payment]; known.status == "success" {
				status = "success" // Paystack does not change its mind.
			} else {
				known.status = status
			}
		})
		s.webhook(pick("charge.success", "charge.failed"), payment, status)
	case 4, 5: // The agent wants money.
		s.withdraw(1000+dice.IntN(4000), s.verified())
	case 6: // An administrator decides.
		if id := s.anyOf("SELECT id FROM withdrawal WHERE state IN ('REQUESTED', 'APPROVED')"); id != "" {
			switch dice.IntN(4) {
			case 0:
				decide("withdrawals/" + id + "/reject")
			case 1:
				s.staff("withdrawals/"+id+"/approve", `{"reason":"By hand","payoutMethod":"MANUAL"}`)
			default:
				decide("withdrawals/" + id + "/approve")
			}
		}
	case 7:
		if dice.IntN(3) == 0 {
			if status, _ := s.payByHand(1000 + dice.IntN(4000)); status >= 500 {
				s.t.Errorf("a manual payout: %d\n%s", status, s.logs)
			}
		}
		if id := s.anyOf("SELECT id FROM withdrawal WHERE state = 'AWAITING_MANUAL_PAYMENT'"); id != "" {
			amount := one[string](s, "SELECT net_amount_minor::text FROM withdrawal WHERE id = $1", id)
			s.staff("withdrawals/"+id+"/"+pick("mark-paid", "cancel"),
				`{"reference":"`+strconv.Itoa(dice.Int())+`","confirmedNetAmountMinor":"`+amount+`"}`)
		}
	case 8: // Paystack goes on with a transfer, and may say so.
		if reference := s.anyOf("SELECT provider_reference FROM transfer_attempt"); reference != "" {
			next := map[string][]string{
				"pending": {"otp", "success", "success", "failed"}, "otp": {"pending", "abandoned"}, "success": {"success", "reversed"},
			}
			s.paystack.change(func() {
				if transfer := s.paystack.transfers[reference]; transfer != nil && next[transfer.Status] != nil {
					transfer.Status = pick(next[transfer.Status]...)
				}
			})
			for range dice.IntN(3) {
				s.webhook("transfer.success", reference, "success")
			}
		}
	case 9: // Buyers get their money back.
		if id := s.anyOf(`SELECT id FROM "order" WHERE fulfillment_state = 'EXCEPTION'`); id != "" {
			decide("orders/fulfillment-exceptions/" + id + "/refund-request")
		}
		if id := s.anyOf("SELECT id FROM refund WHERE state IN ('REQUESTED', 'FAILED')"); id != "" {
			decide("refunds/" + id + "/approve")
		}
		s.finishRefunds(pick("processed", "failed", "needs-attention"))
	case 10: // Background work runs. What fails is tried again later.
		if worker, err := s.app.newWorker(); err == nil {
			_ = worker.RunDue(ctx)
		}
	case 11:
		for _, job := range s.app.jobs() {
			_ = job.Run(ctx)
		}
	}
}

// comeToRest ends all trouble and waits until nothing is left to do.
func (s *shop) comeToRest() {
	s.t.Helper()
	s.paystack.change(func() { s.paystack.trouble = nil })
	for range 12 {
		s.paystack.change(func() {
			for _, transfer := range s.paystack.transfers {
				if transfer.Status == "pending" || transfer.Status == "otp" {
					transfer.Status = "success"
				}
			}
			for _, payment := range s.paystack.payments {
				if payment.status == "ongoing" {
					payment.status = "abandoned"
				}
			}
			for _, refund := range s.paystack.refunds {
				if refund.Status != "failed" {
					refund.Status = "processed"
				}
			}
		})
		s.pass(24 * time.Hour)
		s.work()
		for _, job := range s.app.jobs() {
			if err := job.Run(s.t.Context()); err != nil {
				s.t.Errorf("%s: %v", job.Name, err)
			}
		}
	}
	for what, query := range map[string]string{
		"payments":    "SELECT count(*) FROM payment_attempt WHERE state NOT IN ('SUCCESS', 'FAILED', 'ABANDONED')",
		"withdrawals": "SELECT count(*) FROM withdrawal WHERE state IN ('APPROVED', 'SUBMITTED', 'PENDING', 'AWAITING_MERCHANT_OTP')",
		"refunds":     "SELECT count(*) FROM refund WHERE state IN ('APPROVED', 'SUBMITTING', 'SUBMITTED', 'PENDING')",
		"events":      "SELECT count(*) FROM outbox_event WHERE state <> 'DISPATCHED'",
	} {
		if count := one[int](s, query); count != 0 {
			s.t.Errorf("%d %s never finished", count, what)
		}
	}
}
