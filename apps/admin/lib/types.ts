// What the API answers with, for the parts these screens show.

export type Role = "ADMINISTRATOR" | "SUPPORT"

export interface Operator {
  id: string
  displayName: string
  role: Role
}

/* Reporting ---------------------------------------------------------------- */

export interface StuckEvent {
  id: string
  eventType: string
  state: string
  lastError: string | null
  createdAt: string
}

export interface SystemCheck {
  code: string
  name: string
  status: "PASS" | "FAIL"
  anomalyCount: number
  stuckEvents?: StuckEvent[]
}

export interface Overview {
  invariants?: { auditedAt: string; checks: SystemCheck[] }
  financial: {
    totalGrossSalesMinor: string
    totalAgentCommissionsMinor: string
    totalPlatformNetMinor: string
    totalActiveWalletBalancesMinor: string
    totalActiveHoldsMinor: string
    pendingWithdrawalCount: number
    pendingWithdrawalAmountMinor: string
  }
  fulfillment: {
    totalOrders: number
    paidOrders: number
    pendingOrders: number
    deliveriesCount: {
      pending: number
      submitted: number
      delivered: number
      failed: number
    }
    productSales: Array<{
      productCode: string
      productName: string
      soldCount: number
      availableStock: number
    }>
  }
  operations: { activeAgentCount: number; suspendedAgentCount: number }
}

/* Orders ------------------------------------------------------------------- */

export type DeliveryStatus =
  | "NOT_STARTED"
  | "PENDING"
  | "SUBMITTED"
  | "DELIVERED"
  | "FAILED"
  | "UNKNOWN"
  | "PARTIAL"

export interface Order {
  id: string
  publicReference: string
  productName: string
  quantity: number
  retailTotalMinor: string
  agentProfitTotalMinor: string
  deliveryPhoneMask: string
  paymentState: "UNPAID" | "PAID" | "PARTIALLY_REFUNDED" | "FULLY_REFUNDED"
  fulfillmentState:
    | "PENDING"
    | "COMPLETE"
    | "EXCEPTION"
    | "REFUNDED"
    | "PARTIALLY_REPLACED"
  deliveryStatus: DeliveryStatus
  deliveryChannels: Array<{ channel: "SMS" | "EMAIL"; status: DeliveryStatus }>
  agentName?: string
  createdAt: string
}

export interface Paged<T> {
  items: T[]
  pagination: { currentPage: number; totalPages: number; totalItems: number }
}

/* Products, prices and stock ------------------------------------------------ */

export interface PriceRange {
  basePriceMinor: number
  maximumRetailPriceMinor: number
}

export interface PricedProduct {
  id: string
  name: string
  status: "ACTIVE" | "UNAVAILABLE"
  policy: PriceRange | null
}

export interface AgentSummary {
  id: string
  name: string
  phoneMask: string
  status: "ACTIVE" | "SUSPENDED"
  overrideCount: number
}

export interface Pricing {
  viewerRole: Role
  products: PricedProduct[]
  agents: AgentSummary[]
}

export interface AgentPrice {
  id: string
  productId: string
  productName: string
  /** Null where the agent keeps the price everyone has. */
  basePriceMinor: number | null
  maximumRetailPriceMinor: number | null
  effectiveFrom: string
  reason: string
}

export interface AgentPrices {
  overrides: AgentPrice[]
  products: PricedProduct[]
}

export interface StockCounts {
  total: number
  /** Real vouchers only. */
  available: number
  /** Unsold vouchers for testing. */
  test: number
  reserved: number
  sold: number
  quarantined: number
  void: number
  replaced: number
  refunded: number
}

export interface Batch {
  id: string
  product: { name: string }
  vendorName: string
  vendorReference: string
  acquisitionDate: string
  unitAcquisitionCostMinor: number
  sourceRowCount: number
  acceptedRowCount: number
  importedAt: string
  /** Sold by chosen agents only. */
  isTest: boolean
  /** When the unsold vouchers were taken off sale for good. */
  removedAt: string | null
  uploader: { displayName: string } | null
}

export interface Inventory {
  products: Array<{
    id: string
    name: string
    status: "ACTIVE" | "UNAVAILABLE"
    counts: StockCounts
  }>
  batches: Batch[]
}

export interface BatchDetail extends Batch {
  testAgents: Array<{ id: string; name: string }>
  vouchers: Array<{
    id: string
    serialMask: string
    pinMask: string
    availability: "AVAILABLE" | "RESERVED" | "SOLD" | "QUARANTINED" | "VOID"
    disputeDisposition: "NONE" | "REPLACED" | "REFUNDED"
  }>
}

/* Agents ------------------------------------------------------------------- */

export interface Agent {
  id: string
  name: string
  phoneMask: string
  status: "ACTIVE" | "SUSPENDED"
  createdAt: string
}

export interface SalesPeriod {
  orderCount: number
  unitsSold: number
  agentProfitMinor: string
  platformProfitMinor: string
  retailTotalMinor: string
}

export interface SalesSummary {
  today: SalesPeriod
  thisWeek: SalesPeriod
  total: SalesPeriod
}

export interface Wallet {
  ledgerBalanceMinor: string
  activeHoldsMinor: string
  withdrawableMinor: string
}

/* Money out ---------------------------------------------------------------- */

export type WithdrawalState =
  | "REQUESTED"
  | "APPROVED"
  | "REJECTED"
  | "CANCELLED"
  | "AWAITING_MERCHANT_OTP"
  | "AWAITING_MANUAL_PAYMENT"
  | "SUBMITTED"
  | "PENDING"
  | "SUCCESS"
  | "FAILED"
  | "REVERSED"

export type PayoutMethod = "PAYSTACK" | "MANUAL"

export interface Withdrawal {
  id: string
  state: WithdrawalState
  payoutMethod: PayoutMethod
  netAmountMinor: string
  feeAmountMinor: string
  destinationMask: string
  network: string
  requestedAt: string
  decisionReason?: string | null
  transferStatus: string | null
  manualPaidAt: string | null
  manualReference: string | null
  manualPaidByName: string | null
  agent: {
    id: string
    name: string
    phoneMask: string
    status: "ACTIVE" | "SUSPENDED"
  }
}

export type RefundState =
  | "REQUESTED"
  | "APPROVED"
  | "SUBMITTING"
  | "SUBMITTED"
  | "PENDING"
  | "SUCCESS"
  | "FAILED"
  | "CANCELLED"

export interface Refund {
  id: string
  amountMinor: string
  reason: string
  state: RefundState
  requestedAt: string
  lastError: string | null
  paymentReference: string
  order: { publicReference: string }
}

/** A paid order that got no vouchers, because they had sold out. */
export interface UnfilledOrder {
  id: string
  publicReference: string
  quantity: number
  retailTotalMinor: string
  createdAt: string
  product: { name: string }
  paymentAttempts: Array<{ providerReference: string }>
}
