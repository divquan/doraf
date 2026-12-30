package main

import (
	"time"

	"github.com/divquan/doraf/apps/api/internal/platform/httpx"
)

func perMinute(count int) httpx.Limit { return httpx.Limit{Count: count, Every: time.Minute} }

// limits is every route that one caller may use only so often, whether they
// call directly or through a web app.
var limits = map[string]httpx.Limit{
	"POST /v1/internal-auth/passkeys/registration/options":   perMinute(5),
	"POST /v1/internal-auth/passkeys/registration/verify":    perMinute(10),
	"POST /v1/internal-auth/passkeys/authentication/options": perMinute(10),
	"POST /v1/internal-auth/passkeys/authentication/verify":  perMinute(10),
	// Every page and every action of the admin app reads the session, and a whole
	// office can share one address.
	"GET /v1/internal-auth/session": perMinute(240),

	// Agents also have a limit for each phone number, in internal/agents.
	"POST /v1/agent-auth/registration/otp":      perMinute(10),
	"POST /v1/agent-auth/registration/verify":   perMinute(10),
	"POST /v1/agent-auth/registration/complete": perMinute(10),
	"POST /v1/agent-auth/login/otp":             perMinute(10),
	"POST /v1/agent-auth/login/verify":          perMinute(10),
	"POST /v1/agent-auth/withdrawals/otp":       perMinute(10),
	"POST /v1/agent-auth/withdrawals/verify":    perMinute(10),

	// The storefront asks for the status every five seconds.
	"POST /v1/sales-channels/web/{webSalesId}/orders":                         perMinute(10),
	"GET /v1/sales-channels/web/{webSalesId}/orders/{orderReference}":         perMinute(30),
	"POST /v1/sales-channels/web/{webSalesId}/orders/{orderReference}/retry":  perMinute(10),
	"POST /v1/sales-channels/web/{webSalesId}/orders/{orderReference}/verify": perMinute(10),
	"POST /v1/sales-channels/web/{webSalesId}/orders/{orderReference}/reveal": perMinute(10),

	// An order also has its own limit on codes, in internal/recovery.
	"POST /v1/buyer-recovery/request": perMinute(5),
	"POST /v1/buyer-recovery/verify":  perMinute(10),
	"GET /v1/buyer-recovery/vouchers": perMinute(20),

	// Each of these asks Paystack. A withdrawal needs a fresh code instead.
	"POST /v1/agent-wallet/payout-destination/validate": perMinute(10),
	"POST /v1/agent-wallet/payout-destination":          perMinute(10),
}
