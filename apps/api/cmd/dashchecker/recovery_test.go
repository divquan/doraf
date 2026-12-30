package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
)

func (s *shop) recover(reference string) (int, map[string]any) {
	return s.call("POST", "/v1/buyer-recovery/request", fmt.Sprintf(`{"orderReference":%q}`, reference), s.from(nil))
}

func (s *shop) answer(challenge any, code string) (int, map[string]any) {
	return s.call("POST", "/v1/buyer-recovery/verify",
		fmt.Sprintf(`{"challengeId":%q,"code":%q}`, challenge, code), s.from(nil))
}

func (s *shop) latestCode() string {
	s.t.Helper()
	found := regexp.MustCompile(`verification code is (\d{6})`).FindStringSubmatch(s.hubtel.messages[len(s.hubtel.messages)-1])
	if found == nil {
		s.t.Fatal("no code was sent")
	}
	return found[1]
}

func TestGuessingARecoveryCodeInParallelDoesNotHelp(t *testing.T) {
	s := newShop(t, 5)
	order := s.checkout(1)
	s.pay(order.payment)
	s.work()
	_, challenge := s.recover(order.reference)
	code := s.latestCode()
	var together sync.WaitGroup
	for guess := range 40 {
		together.Go(func() {
			if wrong := fmt.Sprintf("%06d", guess); wrong != code {
				s.answer(challenge["challengeId"], wrong)
			}
		})
	}
	together.Wait()
	if tries := one[int](s, "SELECT attempt_count FROM buyer_recovery_challenge"); tries != 5 {
		t.Errorf("%d tries", tries)
	}
	if status, _ := s.answer(challenge["challengeId"], code); status != http.StatusUnauthorized {
		t.Errorf("the code still works: %d", status)
	}

	// A new code opens the vouchers once, for whoever is first.
	_, challenge = s.recover(order.reference)
	code = s.latestCode()
	opened := make(chan string, 8)
	for range 8 {
		together.Go(func() {
			if _, answer := s.answer(challenge["challengeId"], code); answer["recoveryToken"] != nil {
				opened <- answer["recoveryToken"].(string)
			}
		})
	}
	together.Wait()
	if len(opened) != 1 {
		t.Fatalf("opened %d times", len(opened))
	}
	status, vouchers := s.call("GET", "/v1/buyer-recovery/vouchers", "", bearer(<-opened))
	if status != http.StatusOK || len(vouchers["vouchers"].([]any)) != 1 {
		t.Errorf("%d", status)
	}
	if strings.Contains(s.logs.String(), code) {
		t.Error("the logs contain the code")
	}
}

func TestRecoveryDoesNotTellWhichOrdersExist(t *testing.T) {
	s := newShop(t, 5)
	paid, unpaid := s.checkout(1), s.checkout(1)
	s.pay(paid.payment)
	s.work()
	sent := len(s.hubtel.messages)
	for _, reference := range []string{unpaid.reference, "DRF-" + strings.Repeat("0", 24), paid.reference} {
		if reference == paid.reference {
			if len(s.hubtel.messages) != sent {
				t.Error("sent a code for an order without vouchers")
			}
			s.hubtel.answers = []int{500} // The answer stays the same even now.
		}
		if status, answer := s.recover(reference); status != http.StatusCreated || answer["challengeId"] == nil {
			t.Errorf("%d %v", status, answer)
		}
	}
}

func TestOneOrderCannotBeFloodedWithCodes(t *testing.T) {
	s := newShop(t, 5)
	order := s.checkout(1)
	s.pay(order.payment)
	s.work()
	allowed := 0
	for range 15 { // each from another address
		if status, _ := s.recover(order.reference); status == http.StatusCreated {
			allowed++
		}
	}
	if allowed != 10 {
		t.Errorf("sent %d codes", allowed)
	}
}

func TestTheDailyCheckFindsWhatIsWrong(t *testing.T) {
	s := newShop(t, 10)
	s.pay(s.checkout(2).payment)
	s.checkout(1)
	s.work()
	statuses := func() (found []string) {
		status, answer := s.call("GET", "/v1/admin/reporting/invariants", "", bearer(s.staffToken))
		if status != http.StatusOK {
			t.Fatalf("%d %v", status, answer)
		}
		for _, check := range answer["checks"].([]any) {
			if check := check.(map[string]any); check["status"] == "FAIL" {
				found = append(found, check["code"].(string))
			}
		}
		return found
	}
	if found := statuses(); found != nil {
		t.Errorf("found %v in a healthy shop", found)
	}
	for problem, statement := range map[string]string{
		"a sold voucher is for sale again":  "UPDATE voucher SET availability = 'AVAILABLE' WHERE availability = 'SOLD'",
		"a reservation that nobody holds":   "UPDATE voucher SET availability = 'RESERVED' WHERE availability = 'AVAILABLE'",
		"a voucher that was sold to nobody": "UPDATE voucher SET availability = 'SOLD' WHERE availability = 'AVAILABLE'",
	} {
		s.do("CREATE TABLE before AS SELECT id, availability FROM voucher")
		s.do("ALTER TABLE voucher DISABLE TRIGGER USER")
		s.do(statement)
		if found := statuses(); len(found) != 1 || found[0] != "INVENTORY_STOCK_CONSISTENCY" {
			t.Errorf("%s: found %v", problem, found)
		}
		s.do("UPDATE voucher v SET availability = b.availability FROM before b WHERE b.id = v.id")
		s.do("DROP TABLE before")
	}

	// Work that has stopped counts as a problem, and can be started again.
	s.do("UPDATE outbox_event SET state = 'FAILED', dispatched_at = NULL, attempt_count = 10")
	s.must(s.app.reporting.Audit(t.Context()))
	s.must(s.app.reporting.Audit(t.Context()))
	status, answer := s.call("POST", "/v1/admin/reporting/requeue-outbox", "", bearer(s.staffToken))
	if status != http.StatusCreated || answer["requeuedCount"].(float64) < 1 {
		t.Errorf("%d %v", status, answer)
	}
	s.work()
	if found := statuses(); found != nil {
		t.Errorf("found %v after starting the work again", found)
	}
	if alerts := s.alerts("INVARIANT_DISCREPANCY"); alerts != 1 {
		t.Errorf("%d alerts", alerts)
	}
}
