/** What the API answers to an agent. */

export interface Agent {
  id: string
  tenantId: string
  name: string
  phoneMask: string
  status: "ACTIVE" | "SUSPENDED"
}

export interface PricingRow {
  product: {
    id: string
    code: string
    name: string
    scopeDisclosure: string
    status: "ACTIVE" | "UNAVAILABLE"
  }
  pricing: {
    currency: string
    basePriceMinor: number
    maximumRetailPriceMinor: number
    retailPriceMinor: number | null
    profitMinor: number | null
    source: "DEFAULT" | "AGENT_OVERRIDE"
  }
}

export interface StoreSettings {
  slug: string | null
  webSalesId: string
  subdomainUrl: string
  storeName: string | null
  tagline: string | null
  logoUrl: string | null
  bannerUrl: string | null
  whatsappNumber: string | null
  announcement: string | null
}

export interface AgentOrder {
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
  createdAt: string
}

export interface PageInfo {
  totalItems: number
  totalPages: number
  currentPage: number
}

export interface Paged<T> {
  items: T[]
  pagination: PageInfo
}

export interface SalesWindow {
  orderCount: number
  unitsSold: number
  profitMinor: string
}

export interface SalesSummary {
  today: SalesWindow
  thisWeek: SalesWindow
  total: SalesWindow
}

export interface WalletSummary {
  ledgerBalanceMinor: string
  activeHoldsMinor: string
  withdrawableMinor: string
  isNegative: boolean
}

export interface WalletEntry {
  id: string
  type: string
  amountMinor: string
  description: string
  createdAt: string
  orderReference?: string
}

export interface PayoutDestination {
  network: string
  accountName: string
  phoneMask: string
}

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

export interface Withdrawal {
  id: string
  state: WithdrawalState
  payoutMethod: "PAYSTACK" | "MANUAL"
  netAmountMinor: string
  feeAmountMinor: string
  destinationMask: string
  network: string
  requestedAt: string
  decisionReason: string | null
  manualReference: string | null
}

export interface Onboarding {
  status: "NOT_STARTED" | "IN_PROGRESS" | "COMPLETED"
  steps: Array<{
    id: "store" | "prices" | "products" | "share"
    complete: boolean
  }>
  prices: PricingRow[]
  storefront: {
    url: string
    storeName: string | null
    slug: string | null
    webSalesId: string
  }
}
