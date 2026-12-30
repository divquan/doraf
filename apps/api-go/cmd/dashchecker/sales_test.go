package main

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

// rush lets many buyers order one voucher each at the same moment.
func (s *shop) rush(buyers int) map[int]int {
	var together sync.WaitGroup
	statuses := make([]int, buyers)
	for buyer := range buyers {
		together.Go(func() { statuses[buyer], _ = s.order(1, seal.Token()) })
	}
	together.Wait()
	counts := map[int]int{}
	for _, status := range statuses {
		counts[status]++
	}
	return counts
}

func TestEveryBuyerGetsAVoucherWhileThereAreEnough(t *testing.T) {
	s := newShop(t, 0)
	for range 5 {
		s.restock(20) // exactly enough
		if statuses := s.rush(20); statuses[http.StatusCreated] != 20 {
			t.Errorf("answers: %v", statuses)
		}
	}
	s.checkBooks()
}

func TestTheLastVoucherIsSoldOnce(t *testing.T) {
	s := newShop(t, 0)
	for range 10 {
		s.restock(1)
		if statuses := s.rush(10); statuses[http.StatusCreated] != 1 || statuses[http.StatusConflict] != 9 {
			t.Errorf("answers: %v", statuses)
		}
	}
	s.checkBooks()
}

// Another buyer who is about to give up the last voucher must not turn this one
// away.
func TestABuyerWaitsForAVoucherThatMayComeBack(t *testing.T) {
	s := newShop(t, 1)
	other, err := s.pool.Begin(t.Context())
	s.must(err)
	_, err = other.Exec(t.Context(), "SELECT id FROM voucher FOR UPDATE")
	s.must(err)
	status := make(chan int)
	go func() {
		code, _ := s.order(1, seal.Token())
		status <- code
	}()
	time.Sleep(40 * time.Millisecond)
	s.must(other.Rollback(t.Context()))
	if code := <-status; code != http.StatusCreated {
		t.Error(code)
	}
}

func TestTheSameCheckoutTwiceIsOneOrder(t *testing.T) {
	s := newShop(t, 10)
	var together sync.WaitGroup
	for range 8 {
		together.Go(func() {
			if status, answer := s.order(2, "the-same-key"); status != http.StatusCreated {
				t.Errorf("%d %v", status, answer)
			}
		})
	}
	together.Wait()
	if orders := one[int](s, `SELECT count(*) FROM "order"`); orders != 1 || len(s.paystack.payments) != 1 {
		t.Errorf("%d orders, %d payments", orders, len(s.paystack.payments))
	}
	s.checkBooks()
}

// Paystack may send any webhook late, more than once, and together with others.
func TestWebhooksInAnyOrderHaveOneEffect(t *testing.T) {
	s := newShop(t, 100)
	for round := range 40 {
		order := s.checkout(1 + round%3)
		s.paystack.set(order.payment, "success")
		events := [][2]string{
			{"charge.success", "success"}, {"charge.success", "success"}, {"charge.success", "success"},
			{"charge.failed", "failed"}, {"charge.failed", "abandoned"}, {"charge.dispute.create", "pending"},
		}
		rand.Shuffle(len(events), func(a, b int) { events[a], events[b] = events[b], events[a] })
		var together sync.WaitGroup
		for index, event := range events {
			send := func() {
				if code := s.webhook(event[0], order.payment, event[1]); code != http.StatusOK {
					t.Errorf("%v: %d", events, code)
				}
			}
			if round%2 == 0 || index == 0 {
				send()
			} else {
				together.Go(send)
			}
		}
		together.Wait()
		if state := s.state(order); state != "PAID COMPLETE" {
			t.Errorf("%v: %s", events, state)
		}
	}
	s.checkBooks()
}

func TestTheSameWebhookTwiceIsAppliedOnce(t *testing.T) {
	s := newShop(t, 5)
	order := s.checkout(1)
	s.paystack.set(order.payment, "success")
	body := fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q,"status":"success"}}`, order.payment)
	for range 3 {
		if code := s.send(body); code != http.StatusOK {
			t.Error(code)
		}
	}
	if count := one[int](s, "SELECT count(*) FROM payment_event WHERE processing_state = 'PROCESSED'"); count != 1 {
		t.Errorf("%d events", count)
	}
	s.checkBooks()
}

func TestAnEarlierPaymentThatSucceedsAfterARetry(t *testing.T) {
	s := newShop(t, 1) // The retry holds the only voucher.
	first := s.checkout(1)
	s.fail(first.payment)
	second := s.retry(first)
	s.pay(first.payment)
	if state := s.state(first); state != "PAID COMPLETE" {
		t.Errorf("after the late payment: %s", state)
	}
	s.pay(second.payment)
	s.pay(second.payment)
	s.work()
	if refunds := one[int](s, "SELECT count(*) FROM refund"); refunds != 1 || s.alerts(operations.RefundApprovalRequired) != 1 {
		t.Errorf("%d refunds", refunds)
	}
	s.checkBooks()
}

func TestTwoPaymentsForOneOrderAtTheSameMoment(t *testing.T) {
	s := newShop(t, 60)
	for range 25 {
		first := s.checkout(2)
		s.fail(first.payment)
		second := s.retry(first)
		var together sync.WaitGroup
		for _, reference := range []string{first.payment, second.payment} {
			s.paystack.set(reference, "success")
			together.Go(func() {
				if code := s.webhook("charge.success", reference, "success"); code != http.StatusOK {
					t.Errorf("webhook: %d", code)
				}
			})
		}
		together.Wait()
	}
	if refunds := one[int](s, "SELECT count(*) FROM refund"); refunds != 25 {
		t.Errorf("%d refunds", refunds)
	}
	s.checkBooks()
}

func TestPaidButSoldOut(t *testing.T) {
	s := newShop(t, 1)
	late := s.checkout(1)
	s.fail(late.payment)
	s.pay(s.checkout(1).payment)
	s.pay(late.payment)
	s.pay(late.payment)
	s.work()
	if state := s.state(late); state != "PAID EXCEPTION" || s.alerts(operations.PaidWithoutStock) != 1 {
		t.Errorf("%s, %d alerts", state, s.alerts(operations.PaidWithoutStock))
	}
	if !strings.Contains(s.logs.String(), late.reference) {
		t.Error("the alert does not say which order")
	}
	s.checkBooks()
}

func TestAWrongAmountSellsNothing(t *testing.T) {
	s := newShop(t, 1)
	order := s.checkout(1)
	s.paystack.payments[order.payment].amount = "100"
	s.pay(order.payment)
	s.pay(order.payment)
	s.work()
	if state := s.state(order); state != "UNPAID PENDING" || s.alerts(operations.PaymentMismatch) != 1 {
		t.Errorf("%s, %d alerts", state, s.alerts(operations.PaymentMismatch))
	}
	s.checkBooks()
}

// A payment that never opened must not keep the last voucher from others.
func TestStockComesBackFromPaymentsThatNeverOpened(t *testing.T) {
	s := newShop(t, 1)
	s.checkout(1)
	s.do("UPDATE payment_attempt SET state = 'CREATED', provider_status = 'INITIALIZING', provider_access_code = NULL")
	if status, _ := s.order(1, seal.Token()); status != http.StatusConflict {
		t.Errorf("sold a voucher that is still held: %d", status)
	}
	s.pass(4 * time.Minute)
	s.checkout(1)
	s.checkBooks()
}

func TestStockComesBackWhenNobodyPays(t *testing.T) {
	s := newShop(t, 1)
	order := s.checkout(1)
	verify := func() string {
		s.must(s.app.orders.VerifyWaiting(t.Context()))
		return one[string](s, "SELECT state FROM inventory_reservation")
	}
	s.pass(4 * time.Minute)
	if state := verify(); state != "ACTIVE" {
		t.Errorf("4 minutes after checkout: %s", state)
	}
	s.pass(5 * time.Minute)
	if state := verify(); state != "RELEASED" {
		t.Errorf("9 minutes after checkout: %s", state)
	}
	s.checkBooks()

	// The money comes after all.
	s.paystack.set(order.payment, "success")
	s.pass(16 * time.Minute)
	verify()
	if state := s.state(order); state != "PAID COMPLETE" {
		t.Error(state)
	}
	s.checkBooks()
}

func TestRefusedMessagesAreSentAgain(t *testing.T) {
	s := newShop(t, 5)
	s.hubtel.answers = []int{400, 429, 401}
	order := s.checkout(1)
	s.pay(order.payment)
	for _, wait := range []time.Duration{0, time.Minute, 4 * time.Minute, 10 * time.Minute, time.Hour} {
		if wait > 0 {
			sent := len(s.hubtel.about(order))
			s.pass(wait - time.Second)
			if s.work(); len(s.hubtel.about(order)) != sent && wait != time.Hour {
				t.Errorf("sent again before %s", wait)
			}
			s.pass(time.Second)
		}
		s.work()
	}
	if sent := len(s.hubtel.about(order)); sent != 4 {
		t.Errorf("sent %d times", sent)
	}
	if state := one[string](s, "SELECT state FROM delivery_message"); state != "SUBMITTED" {
		t.Error(state)
	}

	s.hubtel.answers = []int{400, 400, 400, 400}
	order = s.checkout(1)
	s.pay(order.payment)
	for range 6 {
		s.work()
		s.pass(time.Hour)
	}
	if sent := len(s.hubtel.about(order)); sent != 4 || s.alerts(operations.DeliveryFailed) != 1 {
		t.Errorf("sent %d times, %d alerts", sent, s.alerts(operations.DeliveryFailed))
	}
	for _, secret := range []string{"SERIAL0", "777000", "241234567"} {
		if strings.Contains(s.logs.String(), secret) {
			t.Errorf("the logs contain %s", secret)
		}
	}
	s.checkBooks()
}

func TestAMessageThatMayHaveGoneOutIsNotSentAgain(t *testing.T) {
	s := newShop(t, 5)
	s.hubtel.answers = []int{500}
	order := s.checkout(1)
	s.pay(order.payment)
	for range 3 {
		s.work()
		s.pass(time.Hour)
	}
	if sent := len(s.hubtel.about(order)); sent != 1 || s.alerts(operations.DeliveryFailed) != 1 {
		t.Errorf("sent %d times, %d alerts", sent, s.alerts(operations.DeliveryFailed))
	}
}

func TestAScheduledOverrideAppliesInTheNameOfWhoSetIt(t *testing.T) {
	s := newShop(t, 0)
	status, answer := s.call("POST", "/v1/admin/products/"+s.productID+"/agent-overrides/"+s.agentID,
		fmt.Sprintf(`{"maximumRetailPriceMinor":1200,"effectiveFrom":%q,"reason":"Lower price"}`,
			time.Now().Add(time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")),
		http.Header{"Authorization": {"Bearer " + s.staffToken}, "Idempotency-Key": {"an-override"}})
	if status != http.StatusCreated {
		t.Fatalf("%d %v", status, answer)
	}
	price := func() int { return one[int](s, "SELECT retail_price_minor FROM agent_product_price") }
	if s.work(); price() != 1500 {
		t.Error("changed too early")
	}
	s.do("UPDATE agent_pricing_override SET effective_from = now() - interval '1 second'")
	s.pass(time.Hour)
	s.work()
	if price() != 1200 {
		t.Errorf("the price is %d", price())
	}
	if actors := one[int](s, `SELECT count(DISTINCT (actor_internal_user_id, request_id)) FROM audit_event
		WHERE action IN ('AGENT_PRICING_OVERRIDE_CREATED', 'AGENT_RETAIL_PRICE_CLAMPED')`); actors != 1 {
		t.Errorf("%d actors", actors)
	}
}
