/**
 * Every route the API serves. A run fails unless each one was called with both
 * an accepted and a refused request. `only` marks routes that cannot refuse.
 * `brokenBy` names the known problem that keeps a route from ever answering.
 * `nestOnly` marks routes that the Go API has no use for, and `goOnly` routes
 * that are new in it.
 */
interface Route {
  route: string
  only?: "accepted"
  brokenBy?: number
  nestOnly?: true
  goOnly?: true
}

const accepts = (route: string): Route => ({ route, only: "accepted" })
const both = (route: string): Route => ({ route })

const web = "/v1/sales-channels/web/:webSalesId"

export const ROUTES: Route[] = [
  accepts("GET /health/live"),
  // Refusing would mean taking the database away from every other test.
  accepts("GET /health/ready"),
  accepts("GET /v1/catalog/products"),
  { route: "POST /internal/tasks/outbox", nestOnly: true },

  both("POST /v1/agent-auth/registration/otp"),
  both("POST /v1/agent-auth/registration/verify"),
  both("POST /v1/agent-auth/registration/complete"),
  both("POST /v1/agent-auth/login/otp"),
  both("POST /v1/agent-auth/login/verify"),
  both("POST /v1/agent-auth/withdrawals/otp"),
  both("POST /v1/agent-auth/withdrawals/verify"),
  both("GET /v1/agent-auth/session"),
  both("GET /v1/agent-auth/onboarding"),
  both("POST /v1/agent-auth/onboarding"),
  both("POST /v1/agent-auth/logout"),
  both("POST /v1/agent-auth/prices/:productId"),
  both("GET /v1/agent-auth/prices"),
  both("GET /v1/agent-auth/sales-channel"),
  both("GET /v1/agent-auth/orders"),
  both("GET /v1/agent-auth/sales-summary"),

  both(`GET ${web}`),
  both("GET /v1/agent/storefront"),
  both("PATCH /v1/agent/storefront"),

  both(`POST ${web}/orders`),
  both(`GET ${web}/orders/:orderReference`),
  both(`POST ${web}/orders/:orderReference/retry`),
  both(`POST ${web}/orders/:orderReference/verify`),
  both(`POST ${web}/orders/:orderReference/reveal`),
  both("POST /v1/payments/paystack/webhook"),

  both("POST /v1/buyer-recovery/request"),
  both("POST /v1/buyer-recovery/verify"),
  both("GET /v1/buyer-recovery/vouchers"),

  both("GET /v1/agent-wallet/summary"),
  both("GET /v1/agent-wallet/transactions"),
  both("GET /v1/agent-wallet/withdrawals"),
  both("POST /v1/agent-wallet/withdrawals"),
  both("GET /v1/agent-wallet/payout-destination"),
  both("POST /v1/agent-wallet/payout-destination/validate"),
  both("POST /v1/agent-wallet/payout-destination"),

  both("POST /v1/internal-auth/passkeys/registration/options"),
  both("POST /v1/internal-auth/passkeys/registration/verify"),
  accepts("POST /v1/internal-auth/passkeys/authentication/options"),
  both("POST /v1/internal-auth/passkeys/authentication/verify"),
  both("GET /v1/internal-auth/session"),
  both("POST /v1/internal-auth/logout"),
  both("POST /v1/admin/internal-users"),
  both("POST /v1/admin/internal-users/:userId/enrollment-tokens"),

  both("GET /v1/admin/agents/:agentId"),
  both("GET /v1/admin/agents/:agentId/summary"),
  both("GET /v1/admin/agents/:agentId/orders"),
  both("GET /v1/admin/agents/:agentId/pricing-overrides"),
  both("POST /v1/admin/agents/:agentId/pricing-overrides/:overrideId/close"),
  both("POST /v1/admin/agents/:agentId/suspend"),
  both("POST /v1/admin/agents/:agentId/restore"),

  { route: "GET /v1/admin/agents/:agentId/wallet", goOnly: true },
  { route: "POST /v1/admin/agents/:agentId/manual-payouts", goOnly: true },

  both("GET /v1/admin/products/pricing"),
  both("POST /v1/admin/products/:productId/pricing-policies"),
  both("POST /v1/admin/products/:productId/agent-overrides/:agentId"),
  both("POST /v1/admin/products/:productId/status"),

  both("GET /v1/admin/inventory"),
  both("GET /v1/admin/inventory/batches/:batchId"),
  both("POST /v1/admin/inventory/imports/preview"),
  both("POST /v1/admin/inventory/imports"),

  both("GET /v1/admin/orders"),
  both("GET /v1/admin/orders/fulfillment-exceptions"),
  {
    route:
      "POST /v1/admin/orders/fulfillment-exceptions/:orderId/refund-request",
    brokenBy: 9,
  },
  both("GET /v1/admin/refunds"),
  { route: "POST /v1/admin/refunds/:refundId/approve", brokenBy: 9 },

  both("GET /v1/admin/withdrawals"),
  both("POST /v1/admin/withdrawals/:withdrawalId/approve"),
  both("POST /v1/admin/withdrawals/:withdrawalId/reject"),
  both("POST /v1/admin/withdrawals/:withdrawalId/mark-paid"),
  both("POST /v1/admin/withdrawals/:withdrawalId/cancel"),
  both("POST /v1/admin/withdrawals/:withdrawalId/verify-transfer"),
  both("POST /v1/admin/withdrawals/:withdrawalId/finalize-transfer"),

  both("GET /v1/admin/reporting/overview"),
  both("GET /v1/admin/reporting/invariants"),
  both("POST /v1/admin/reporting/requeue-outbox"),
]

const patterns = ROUTES.map(({ route }) => ({
  route,
  // Fixed segments win over parameters, as they do in the API's router.
  parameters: route.split(":").length,
  expression: new RegExp(`^${route.replace(/:\w+/g, "[^/]+")}$`),
})).sort((left, right) => left.parameters - right.parameters)

export function routeFor(method: string, path: string): string {
  const request = `${method} ${path.split("?")[0]}`
  const match = patterns.find(({ expression }) => expression.test(request))
  if (!match) throw new Error(`${request} is missing from src/routes.ts`)
  return match.route
}
