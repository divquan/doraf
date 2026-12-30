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
	"github.com/divquan/doraf/apps/api-go/internal/platform/paystack"
	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

// The fee of a withdrawal.
const fee = 100

func bearer(token string) http.Header { return http.Header{"Authorization": {"Bearer " + token}} }

func (s *shop) staff(path, body string) (int, map[string]any) {
	return s.call("POST", "/v1/admin/"+path, body, bearer(s.staffToken))
}

// earn gives the agent a balance, as one large sale would.
func (s *shop) earn(amount int) {
	s.t.Helper()
	s.do("INSERT INTO wallet_account (agent_id, updated_at) VALUES ($1, now()) ON CONFLICT DO NOTHING", s.agentID)
	s.do(`INSERT INTO ledger_entry (wallet_account_id, type, amount_minor, source_type, source_id)
		SELECT id, 'ADJUSTMENT_CREDIT', $1, 'TEST', gen_random_uuid()::text FROM wallet_account`, amount)
}

// payTo changes where the agent wants their money.
func (s *shop) payTo(recipient string) {
	s.t.Helper()
	s.do("UPDATE transfer_recipient SET active = false")
	s.do(`INSERT INTO transfer_recipient (agent_id, network, phone_mask, recipient_code, account_name, phone_fingerprint, updated_at)
		VALUES ($1, 'MTN', '4567', $2, 'AMA', (SELECT phone_fingerprint FROM agent WHERE id = $1), now())
		ON CONFLICT (recipient_code) DO UPDATE SET active = true`, s.agentID, recipient)
}

// verified returns what an agent gets for the right SMS code.
func (s *shop) verified() string {
	s.t.Helper()
	token := seal.Token()
	s.do(`INSERT INTO otp_challenge (purpose, agent_id, phone_ciphertext, phone_fingerprint, phone_mask, encryption_key_id,
			verifier_fingerprint, max_attempts, expires_at, consumed_at, completion_token_fingerprint, completion_expires_at)
		VALUES ('AGENT_WITHDRAWAL', $1, '\x01', '\x01', '4567', 'key', '\x01', 5, now(), now(), $2, now() + interval '1 day')`,
		s.agentID, seal.Fingerprint(s.app.settings.Keys.OTPFingerprint, "dashchecker:agent-registration:v1", token))
	return token
}

func (s *shop) withdraw(amount int, token string) (int, string) {
	status, answer := s.call("POST", "/v1/agent-wallet/withdrawals",
		fmt.Sprintf(`{"netAmountMinor":"%d","network":"MTN","withdrawalToken":%q}`, amount, token), bearer(s.agentToken))
	id, _ := answer["id"].(string)
	return status, id
}

// approved is a withdrawal that is on its way to Paystack.
func (s *shop) approved(amount int) string {
	s.t.Helper()
	status, id := s.withdraw(amount, s.verified())
	if status != http.StatusCreated {
		s.t.Fatalf("withdrawal: %d\n%s", status, s.logs)
	}
	if status, answer := s.staff("withdrawals/"+id+"/approve", `{"reason":"Fine"}`); status != http.StatusCreated {
		s.t.Fatalf("approval: %d %v", status, answer)
	}
	return id
}

func (s *shop) withdrawal(id string) string {
	s.t.Helper()
	return one[string](s, "SELECT state FROM withdrawal WHERE id = $1", id)
}

func transferOf(id string) string { return "dashchecker_wd_" + strings.ReplaceAll(id, "-", "") }

func (s *shop) hearTransfer(id, status string) {
	s.t.Helper()
	s.paystack.change(func() { s.paystack.transfers[transferOf(id)].Status = status })
	if code := s.webhook("transfer."+status, transferOf(id), status); code != http.StatusOK {
		s.t.Fatalf("webhook: %d\n%s", code, s.logs)
	}
}

func (s *shop) checkTransfers() {
	s.t.Helper()
	s.pass(11 * time.Minute)
	s.must(s.app.wallet.CheckTransfers(s.t.Context()))
}

func (s *shop) checkRefunds(after time.Duration) {
	s.t.Helper()
	s.pass(after)
	s.must(s.app.refunds.CheckRefunds(s.t.Context()))
}

// checkPayouts compares what Paystack paid with what our books say.
func (s *shop) checkPayouts() {
	s.t.Helper()
	s.checkBooks()
	s.paystack.change(func() {
		paid := 0
		for _, transfer := range s.paystack.transfers {
			if transfer.Status == "success" {
				paid += transfer.Amount
			}
		}
		if booked := one[int](s, `SELECT COALESCE(sum(net_amount_minor), 0)::int FROM withdrawal
			WHERE state = 'SUCCESS' AND manual_paid_at IS NULL`); booked != paid {
			s.t.Errorf("Paystack paid %d, the books say %d", paid, booked)
		}
		returned, live := 0, map[string]int{}
		for _, refund := range s.paystack.refunds {
			if refund.Status != "failed" {
				live[refund.Payment]++
			}
			if refund.Status == "processed" {
				returned++
			}
		}
		for payment, times := range live {
			if times > 1 {
				s.t.Errorf("payment %s was refunded %d times", payment, times)
			}
		}
		if booked := one[int](s, "SELECT count(*) FROM refund WHERE state = 'SUCCESS'"); booked != returned {
			s.t.Errorf("Paystack made %d refunds, the books say %d", returned, booked)
		}
	})
}

func TestWithdrawalsAtTheSameMomentCannotOverspend(t *testing.T) {
	s := newShop(t, 100)
	s.payTo("RCP_1")
	for round := range 20 {
		s.earn(10_000)
		order := s.checkout(1)
		var together sync.WaitGroup
		statuses := make([]int, 12)
		for index := range statuses {
			amount, token := 1000+rand.IntN(3000), s.verified()
			together.Go(func() { statuses[index], _ = s.withdraw(amount, token) })
		}
		// Sales and decisions go on meanwhile.
		together.Go(func() { s.pay(order.payment) })
		if round > 0 {
			id := one[string](s, "SELECT id FROM withdrawal WHERE state = 'REQUESTED' LIMIT 1")
			together.Go(func() { s.staff("withdrawals/"+id+"/reject", `{"reason":"Not now"}`) })
		}
		together.Wait()
		made := 0
		for _, status := range statuses {
			switch status {
			case http.StatusCreated:
				made++
			case http.StatusConflict:
			default:
				t.Errorf("a withdrawal answered %d", status)
			}
		}
		if made == 0 || made == len(statuses) {
			t.Errorf("%d of %d withdrawals were accepted", made, len(statuses))
		}
		s.checkBooks()
	}
}

func TestACodeIsGoodForOneWithdrawal(t *testing.T) {
	s := newShop(t, 0)
	s.payTo("RCP_1")
	s.earn(100_000)
	token := s.verified()
	var together sync.WaitGroup
	for range 8 {
		together.Go(func() { s.withdraw(1000, token) })
	}
	together.Wait()
	if count := one[int](s, "SELECT count(*) FROM withdrawal"); count != 1 {
		t.Errorf("%d withdrawals", count)
	}
}

func TestDecisionsAtTheSameMomentCountOnce(t *testing.T) {
	s := newShop(t, 0)
	s.payTo("RCP_1")
	s.earn(100_000)
	for range 15 {
		_, id := s.withdraw(1000, s.verified())
		var together sync.WaitGroup
		statuses := make([]int, 6)
		for index := range statuses {
			action := []string{"approve", "reject"}[index%2]
			together.Go(func() { statuses[index], _ = s.staff("withdrawals/"+id+"/"+action, `{"reason":"Fine"}`) })
		}
		together.Wait()
		made := 0
		for _, status := range statuses {
			if status == http.StatusCreated {
				made++
			}
		}
		if made != 1 {
			t.Errorf("answers: %v", statuses)
		}
	}
	s.work()
	s.checkPayouts()
}

func TestAnUnclearTransferIsPaidOnce(t *testing.T) {
	for _, problem := range []string{lost, answered} {
		t.Run(problem, func(t *testing.T) {
			s := newShop(t, 0)
			s.payTo("RCP_1")
			s.earn(5_000)
			s.paystack.trouble = func() string { s.paystack.trouble = nil; return problem }
			id := s.approved(1000)
			s.work()
			if state := s.withdrawal(id); state != "PENDING" {
				t.Errorf("after the unclear answer: %s", state)
			}
			// Too early to send it again.
			s.pass(5 * time.Minute)
			s.must(s.app.wallet.CheckTransfers(t.Context()))
			s.paystack.change(func() {
				if sent := len(s.paystack.transfers) > 0; sent != (problem == answered) {
					t.Error("sent again too early")
				}
			})
			s.checkTransfers()
			s.hearTransfer(id, "success")
			s.hearTransfer(id, "success")
			if state := s.withdrawal(id); state != "SUCCESS" {
				t.Error(state)
			}
			s.checkPayouts()
		})
	}
}

func TestARefusedTransferFreesTheMoney(t *testing.T) {
	s := newShop(t, 0)
	s.payTo("RCP_1")
	s.earn(1100)
	s.paystack.trouble = func() string { s.paystack.trouble = nil; return refused }
	id := s.approved(1000)
	s.work()
	if state := s.withdrawal(id); state != "FAILED" {
		t.Error(state)
	}
	s.approved(1000) // The same money can be asked for again.
	s.checkPayouts()
}

func TestTheAccountThatWasApprovedIsPaid(t *testing.T) {
	s := newShop(t, 0)
	s.earn(10_000)
	s.payTo("RCP_1")
	id := s.approved(1000)
	// NestJS did not write down the account.
	old := s.approved(1000)
	s.do("ALTER TABLE withdrawal DISABLE TRIGGER USER")
	s.do("UPDATE withdrawal SET transfer_recipient_id = NULL WHERE id = $1", old)
	s.do("ALTER TABLE withdrawal ENABLE TRIGGER USER")
	s.payTo("RCP_2")
	s.work()
	s.paystack.change(func() {
		for _, id := range []string{id, old} {
			if to := s.paystack.transfers[transferOf(id)].recipient; to != "RCP_1" {
				t.Errorf("paid to %s", to)
			}
		}
	})
}

func TestAnAgentHasOnePayoutAccount(t *testing.T) {
	s := newShop(t, 0)
	var together sync.WaitGroup
	for index := range 8 {
		together.Go(func() {
			body := fmt.Sprintf(`{"network":%q}`, paystack.Networks[index%3])
			status, answer := s.call("POST", "/v1/agent-wallet/payout-destination", body, bearer(s.agentToken))
			if status != http.StatusCreated {
				t.Errorf("%d %v", status, answer)
			}
		})
	}
	together.Wait()
	if active := one[int](s, "SELECT count(*) FROM transfer_recipient WHERE active"); active != 1 {
		t.Errorf("%d active accounts", active)
	}
	if code := one[string](s, "SELECT string_agg(DISTINCT recipient_code, ' ') FROM transfer_recipient"); code != "RCP_0241234567" {
		t.Errorf("accounts: %s", code)
	}
	if strings.Contains(s.logs.String(), "24123456") {
		t.Error("the logs contain a phone number")
	}
}

// An agent could once save any number.
func TestAnotherNumberThanTheRegisteredOneIsNeverPaid(t *testing.T) {
	s := newShop(t, 0)
	s.earn(10_000)
	s.payTo("RCP_1")
	s.do("UPDATE transfer_recipient SET phone_fingerprint = '\\x02'")
	if status, _ := s.withdraw(1000, s.verified()); status != http.StatusBadRequest {
		t.Errorf("a withdrawal to another number: %d", status)
	}
	status, answer := s.call("POST", "/v1/agent-wallet/payout-destination",
		`{"network":"MTN","accountNumber":"0207654321"}`, bearer(s.agentToken))
	if status != http.StatusBadRequest {
		t.Errorf("%d %v", status, answer)
	}
	if status, answer = s.call("POST", "/v1/agent-wallet/payout-destination", `{"network":"MTN"}`, bearer(s.agentToken)); status != http.StatusCreated {
		t.Errorf("%d %v", status, answer)
	}
	s.approved(1000)
}

// payByHand pays without a request from the agent.
func (s *shop) payByHand(amount int) (int, string) {
	status, answer := s.staff("agents/"+s.agentID+"/manual-payouts",
		fmt.Sprintf(`{"netAmountMinor":"%d","destination":"Cash at the office","reason":"No Mobile Money"}`, amount))
	id, _ := answer["id"].(string)
	return status, id
}

func TestAPayoutThatAnAdministratorStarts(t *testing.T) {
	s := newShop(t, 0)
	if status, _ := s.payByHand(1000); status != http.StatusConflict {
		t.Errorf("without a wallet: %d", status)
	}
	s.earn(2200)
	if status, _ := s.payByHand(2101); status != http.StatusConflict {
		t.Errorf("more than the balance: %d", status)
	}
	status, id := s.payByHand(1000)
	if status != http.StatusCreated || s.withdrawal(id) != "AWAITING_MANUAL_PAYMENT" {
		t.Fatalf("%d %s\n%s", status, id, s.logs)
	}
	s.checkBooks()
	if status, _ := s.payByHand(1000); status != http.StatusConflict {
		t.Errorf("a second one while the first is open: %d", status)
	}
	paid := `{"reference":"receipt 17","confirmedNetAmountMinor":"1000"}`
	if status, answer := s.staff("withdrawals/"+id+"/mark-paid", paid); status != http.StatusCreated {
		t.Errorf("%d %v", status, answer)
	}
	_, second := s.payByHand(1000)
	if status, answer := s.staff("withdrawals/"+second+"/cancel", `{"reason":"Not needed"}`); status != http.StatusCreated {
		t.Errorf("%d %v", status, answer)
	}
	if balance := one[int](s, "SELECT sum(amount_minor) FROM ledger_entry"); balance != 1100 {
		t.Errorf("the balance is %d", balance)
	}
	if count := one[int](s, "SELECT count(*) FROM audit_event WHERE action = 'MANUAL_PAYOUT_STARTED'"); count != 2 {
		t.Errorf("%d audit events", count)
	}
	s.do("UPDATE agent SET status = 'SUSPENDED'")
	if status, _ := s.payByHand(1000); status != http.StatusConflict {
		t.Errorf("a suspended agent: %d", status)
	}
	s.work()
	if len(s.paystack.transfers) != 0 {
		t.Error("Paystack paid too")
	}
	s.checkPayouts()
}

func TestPayoutsOfBothKindsAtTheSameMomentCannotOverspend(t *testing.T) {
	s := newShop(t, 0)
	s.payTo("RCP_1")
	for range 20 {
		s.earn(3000)
		var together sync.WaitGroup
		byHand := make([]string, 4)
		for index := range byHand {
			token := s.verified()
			together.Go(func() { _, byHand[index] = s.payByHand(1500) })
			together.Go(func() { s.withdraw(1500, token) })
		}
		together.Wait()
		s.checkBooks()
		if open := one[int](s, "SELECT count(*) FROM withdrawal WHERE state = 'AWAITING_MANUAL_PAYMENT'"); open > 1 {
			t.Errorf("%d open manual payouts", open)
		}
		for _, id := range byHand {
			if id != "" {
				s.staff("withdrawals/"+id+"/cancel", `{"reason":"Again"}`)
			}
		}
	}
}

func TestMoneyThatComesBackOrLeavesLate(t *testing.T) {
	s := newShop(t, 0)
	s.payTo("RCP_1")
	s.earn(10_000)
	id := s.approved(1000)
	s.work()
	for _, status := range []string{"otp", "pending", "success", "failed", "reversed", "success"} {
		s.hearTransfer(id, status)
	}
	if state := s.withdrawal(id); state != "REVERSED" {
		t.Error(state)
	}

	// Paystack said it failed, the agent took the money again, and then it was
	// paid after all. That is a debt, and somebody has to know.
	late := s.approved(1000)
	s.work()
	s.hearTransfer(late, "failed")
	s.hearTransfer(late, "success")
	s.hearTransfer(late, "success")
	s.work()
	if state := s.withdrawal(late); state != "SUCCESS" || s.alerts(operations.TransferPaidLate) != 1 {
		t.Errorf("%s, %d alerts", state, s.alerts(operations.TransferPaidLate))
	}
	if balance := one[int](s, "SELECT sum(amount_minor) FROM ledger_entry"); balance != 10_000-fee-1000-fee {
		t.Errorf("the balance is %d", balance)
	}
}

func TestMoneyThatComesBackWithoutAWebhook(t *testing.T) {
	s := newShop(t, 0)
	s.payTo("RCP_1")
	s.earn(10_000)
	id := s.approved(1000)
	s.work()
	s.hearTransfer(id, "success")
	s.checkTransfers()
	s.paystack.change(func() { s.paystack.transfers[transferOf(id)].Status = "reversed" })
	s.pass(24 * time.Hour)
	s.checkTransfers()
	if state := s.withdrawal(id); state != "REVERSED" {
		t.Error(state)
	}
	s.checkPayouts()
}

func TestATransferOfAnotherAmountIsNotBooked(t *testing.T) {
	s := newShop(t, 0)
	s.payTo("RCP_1")
	s.earn(10_000)
	id := s.approved(1000)
	s.work()
	s.paystack.change(func() { s.paystack.transfers[transferOf(id)].Amount = 999 })
	s.hearTransfer(id, "success")
	s.hearTransfer(id, "success")
	s.work()
	if state := s.withdrawal(id); state != "PENDING" || s.alerts(operations.TransferMismatch) != 1 {
		t.Errorf("%s, %d alerts", state, s.alerts(operations.TransferMismatch))
	}
	s.checkBooks()
}

// paidTwice returns the refund for an order whose buyer paid twice.
func (s *shop) paidTwice() string {
	s.t.Helper()
	first := s.checkout(1)
	s.fail(first.payment)
	second := s.retry(first)
	s.pay(second.payment)
	s.pay(first.payment)
	return one[string](s, `SELECT r.id FROM refund r JOIN "order" o ON o.id = r.order_id WHERE o.public_reference = $1`, first.reference)
}

func (s *shop) approveRefund(id string) {
	s.t.Helper()
	if status, answer := s.staff("refunds/"+id+"/approve", `{"reason":"Paid twice"}`); status != http.StatusCreated {
		s.t.Fatalf("refund approval: %d %v", status, answer)
	}
}

func (s *shop) refund(id string) string {
	s.t.Helper()
	return one[string](s, "SELECT state FROM refund WHERE id = $1", id)
}

// finishRefunds lets Paystack complete everything it has.
func (s *shop) finishRefunds(status string) {
	s.paystack.change(func() {
		for _, refund := range s.paystack.refunds {
			if refund.Status == "pending" {
				refund.Status = status
			}
		}
	})
}

func TestAnUnclearRefundIsMadeOnce(t *testing.T) {
	for _, problem := range []string{lost, answered} {
		t.Run(problem, func(t *testing.T) {
			s := newShop(t, 5)
			id := s.paidTwice()
			s.paystack.trouble = func() string { s.paystack.trouble = nil; return problem }
			s.approveRefund(id)
			s.work()
			if state := s.refund(id); state != "PENDING" {
				t.Errorf("after the unclear answer: %s", state)
			}
			s.checkRefunds(10 * time.Minute)
			if problem == lost {
				if state := s.refund(id); state != "PENDING" {
					t.Errorf("given up too early: %s", state)
				}
				s.checkRefunds(time.Hour)
				if state := s.refund(id); state != "FAILED" {
					t.Errorf("after an hour: %s", state)
				}
				s.work()
				if s.alerts(operations.RefundNeedsAttention) != 1 {
					t.Error("nobody was told")
				}
				s.approveRefund(id)
				s.work()
			}
			s.finishRefunds("processed")
			s.checkRefunds(10 * time.Minute)
			if state := s.refund(id); state != "SUCCESS" {
				t.Error(state)
			}
			s.checkPayouts()
		})
	}
}

// Somebody may click the button in Paystack instead.
func TestARefundThatWasMadeByHandIsNotMadeAgain(t *testing.T) {
	s := newShop(t, 5)
	id := s.paidTwice()
	payment := one[string](s, `SELECT a.provider_reference FROM refund r JOIN payment_attempt a ON a.id = r.payment_attempt_id`)
	s.paystack.change(func() {
		s.paystack.refunds = append(s.paystack.refunds, &fakeRefund{1, payment, "processed", 1500, "GHS"})
	})
	s.approveRefund(id)
	s.work()
	if state := s.refund(id); state != "SUCCESS" {
		t.Error(state)
	}
	s.checkPayouts()
}

func TestAnOrderWithoutVouchersIsRefunded(t *testing.T) {
	s := newShop(t, 1)
	late := s.checkout(1)
	s.fail(late.payment)
	s.pay(s.checkout(1).payment)
	s.pay(late.payment)
	order := one[string](s, `SELECT id FROM "order" WHERE public_reference = $1`, late.reference)
	path := "orders/fulfillment-exceptions/" + order + "/refund-request"
	var together sync.WaitGroup
	for range 5 {
		together.Go(func() { s.staff(path, `{"reason":"Sold out"}`) })
	}
	together.Wait()
	id := one[string](s, "SELECT id FROM refund") // exactly one
	s.approveRefund(id)
	s.work()
	s.finishRefunds("failed")
	s.checkRefunds(10 * time.Minute)
	if state := s.refund(id); state != "FAILED" {
		t.Error(state)
	}
	s.approveRefund(id)
	s.work()
	s.finishRefunds("processed")
	s.checkRefunds(10 * time.Minute)
	if state := s.state(late); state != "FULLY_REFUNDED REFUNDED" {
		t.Error(state)
	}
	s.checkPayouts()
	if err := s.app.reporting.Audit(t.Context()); err != nil {
		t.Error(err)
	}
	if strings.Contains(s.logs.String(), "records do not add up") {
		t.Error("a refunded order still counts as a problem")
	}
}
