package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/seal"
)

// A buyer orders, pays, and gets their vouchers, while the API is killed at one
// step. Every round kills it at a later step, until it survives to the end. A
// step is a message to the database: at one, either the message is lost, or it
// arrives and the answer is lost.
func TestACrashAtAnyStepLosesNothing(t *testing.T) {
	const parts = 4 // that run at the same time, each on every fourth step
	for part := range parts {
		for _, arrives := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d_%t", part, arrives), func(t *testing.T) {
				t.Parallel()
				s := newShop(t, 100)
				crashes := 0
				for step := part + 1; ; step += parts {
					api := s.startAPI(step, arrives)
					s.sellThrough(api)
					crashed := api.crashed()
					api.stop()
					if t.Failed() {
						t.Fatalf("killed at database message %d of the round", step)
					}
					if !crashed {
						break
					}
					crashes++
				}
				s.checkBooks()
				t.Logf("survived %d crashes", crashes)
				if crashes < 5 {
					t.Error("the API was hardly ever killed")
				}
			})
		}
	}
}

// Fewer round trips keep vouchers locked for less time. NestJS needed about 24.
func TestCheckoutNeedsFewRoundTrips(t *testing.T) {
	s := newShop(t, 100)
	api := s.startAPI(1<<60, false)
	defer api.stop()
	checkout := func() bool {
		status, _ := api.call("POST", s.path, fmt.Sprintf(
			`{"productId":%q,"quantity":5,"deliveryPhone":"0241234567","deliveryPhoneConfirmation":"0241234567"}`,
			s.productID), s.from(http.Header{"Idempotency-Key": {seal.Token()}}))
		return status == http.StatusCreated
	}
	api.until("ready", checkout)
	least := int64(1000)
	for range 10 { // The first ones also prepare statements.
		before := api.database.messages.Load()
		if !checkout() {
			t.Fatal("no checkout")
		}
		least = min(least, api.database.messages.Load()-before)
	}
	// Six of these are the transaction. The others find the shop, save the
	// payment, and read the answer.
	if t.Logf("%d round trips", least); least > 9 {
		t.Error("too many")
	}
}

// sellThrough does what a buyer's browser, Paystack, and time do.
func (s *shop) sellThrough(api *runningAPI) {
	s.t.Helper()
	key := seal.Token()
	purchase := fmt.Sprintf(
		`{"productId":%q,"quantity":2,"deliveryPhone":"0241234567","deliveryPhoneConfirmation":"0241234567"}`, s.productID)
	var order sale
	api.until("checked out", func() bool {
		status, answer := api.call("POST", s.path, purchase, s.from(http.Header{"Idempotency-Key": {key}}))
		if status != http.StatusCreated {
			return false
		}
		order = s.read(answer)
		_, isOpen := answer["payment"].(map[string]any)["accessCode"]
		return isOpen
	})
	if s.t.Failed() {
		return
	}
	s.paystack.set(order.payment, "success")
	body := fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q,"status":"success"}}`, order.payment)
	api.until("told about the payment", func() bool {
		status, _ := api.call("POST", "/v1/payments/paystack/webhook", body,
			http.Header{"X-Paystack-Signature": {sign(body)}})
		return status == http.StatusOK
	})
	api.until("sent the vouchers", func() bool {
		return one[int](s, `SELECT count(*) FROM delivery_message m JOIN "order" o ON o.id = m.order_id
			WHERE o.public_reference = $1 AND m.state = 'SUBMITTED'`, order.reference) == 2
	})
	api.until("finished", func() bool {
		return one[int](s, "SELECT count(*) FROM outbox_event WHERE state <> 'DISPATCHED'") == 0
	})
	if state := s.state(order); state != "PAID COMPLETE" {
		s.t.Errorf("the order is %s", state)
	}
	if attempts := one[int](s, `SELECT count(*) FROM payment_attempt a JOIN "order" o ON o.id = a.order_id
		WHERE o.public_reference = $1`, order.reference); attempts != 1 {
		s.t.Errorf("%d payments", attempts)
	}
	// Dying between sending a message and saving that sends it twice.
	sent := map[string]int{}
	for _, message := range s.hubtel.about(order) {
		sent[message]++
	}
	if len(sent) != 2 {
		s.t.Errorf("sent %d of 2 messages", len(sent))
	}
	for _, times := range sent {
		if times > 2 {
			s.t.Errorf("sent a message %d times", times)
		}
	}
}

type runningAPI struct {
	shop     *shop
	url      string
	database *fragileDatabase
	settings []string
	mutex    sync.Mutex
	process  *exec.Cmd
	died     chan struct{}
	output   lockedBuffer
}

// startAPI runs the real program and kills it at the given database message.
func (s *shop) startAPI(killAt int, arrives bool) *runningAPI {
	s.t.Helper()
	api := &runningAPI{shop: s}
	address, err := url.Parse(s.settings["DATABASE_URL"])
	s.must(err)
	api.database = newFragileDatabase(s.t, address.Host, killAt, arrives, api.kill)
	address.Host = api.database.listener.Addr().String()
	port := strconv.Itoa(freePort(s.t))
	api.url = "http://127.0.0.1:" + port
	api.settings = []string{"TEST_AS_API=1", "PORT=" + port}
	for name, value := range s.settings {
		if name == "DATABASE_URL" {
			value = address.String()
		}
		api.settings = append(api.settings, name+"="+value)
	}
	api.start()
	return api
}

func (a *runningAPI) start() {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	a.process = exec.Command(os.Args[0], "serve")
	a.process.Env = a.settings
	a.process.Stdout, a.process.Stderr = &a.output, &a.output
	a.shop.must(a.process.Start())
	a.died = make(chan struct{})
	go func(process *exec.Cmd, died chan struct{}) { _ = process.Wait(); close(died) }(a.process, a.died)
}

func (a *runningAPI) kill() {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	_ = a.process.Process.Kill()
	<-a.died
}

func (a *runningAPI) isDead() bool {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	select {
	case <-a.died:
		return true
	default:
		return false
	}
}

func (a *runningAPI) crashed() bool { return a.database.messages.Load() >= a.database.killAt }

func (a *runningAPI) stop() {
	a.kill()
	a.database.listener.Close()
}

// until tries again and again, and starts the API again when it has died. Then
// enough time passes for its leases to end.
func (a *runningAPI) until(what string, done func() bool) {
	a.shop.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !done() {
		if a.shop.t.Failed() {
			return
		}
		if time.Now().After(deadline) {
			a.shop.t.Errorf("not %s in time\n%s", what, a.output.String())
			return
		}
		if a.isDead() {
			a.shop.pass(2 * time.Minute)
			a.start()
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (a *runningAPI) call(method, path, body string, header http.Header) (int, map[string]any) {
	ctx, cancel := context.WithTimeout(a.shop.t.Context(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, a.url+path, strings.NewReader(body))
	a.shop.must(err)
	request.Header = header
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, nil
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, nil
	}
	var answer map[string]any
	_ = json.Unmarshal(raw, &answer)
	return response.StatusCode, answer
}

// fragileDatabase passes everything on to the real one until a certain message
// from the API, and then kills the API.
type fragileDatabase struct {
	listener net.Listener
	real     string
	killAt   int64
	arrives  bool // the fatal message still arrives; only the answer is lost
	kill     func()
	messages atomic.Int64
}

func newFragileDatabase(t *testing.T, real string, killAt int, arrives bool, kill func()) *fragileDatabase {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	database := &fragileDatabase{listener: listener, real: real, killAt: int64(killAt), arrives: arrives, kill: kill}
	go func() {
		for {
			client, err := listener.Accept()
			if errors.Is(err, net.ErrClosed) {
				return
			} else if err == nil {
				go database.connect(client)
			}
		}
	}()
	return database
}

func (d *fragileDatabase) connect(client net.Conn) {
	defer client.Close()
	server, err := net.Dial("tcp", d.real)
	if err != nil {
		return
	}
	defer server.Close()
	var fatal atomic.Bool
	go func() {
		defer client.Close()
		answer := make([]byte, 64<<10)
		for {
			size, err := server.Read(answer)
			if fatal.Load() {
				d.kill()
				return
			}
			if size > 0 {
				_, _ = client.Write(answer[:size])
			}
			if err != nil {
				return
			}
		}
	}()
	message := make([]byte, 64<<10)
	for {
		size, err := client.Read(message)
		if err != nil {
			return
		}
		if d.messages.Add(1) == d.killAt {
			if !d.arrives {
				d.kill()
				return
			}
			fatal.Store(true)
		}
		if _, err := server.Write(message[:size]); err != nil {
			return
		}
	}
}
