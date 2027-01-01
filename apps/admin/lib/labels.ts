import { type BadgeVariant } from "@workspace/ui/components/badge"
import { count } from "@workspace/ui/lib/format"

import {
  type BatchDetail,
  type DeliveryStatus,
  type Order,
  type RefundState,
  type Role,
  type SystemCheck,
  type WithdrawalState,
} from "@/lib/types"

interface Label {
  text: string
  variant: BadgeVariant
}

export const roleName: Record<Role, string> = {
  ADMINISTRATOR: "Administrator",
  SUPPORT: "Support",
}

/** One status per order. `deliveryNote` says how the vouchers travelled. */
export function orderLabel(order: Order): Label {
  if (order.paymentState === "UNPAID")
    return { text: "Not paid", variant: "neutral" }
  if (
    order.paymentState === "FULLY_REFUNDED" ||
    order.fulfillmentState === "REFUNDED"
  )
    return { text: "Refunded", variant: "neutral" }
  if (order.paymentState === "PARTIALLY_REFUNDED")
    return { text: "Partly refunded", variant: "neutral" }
  if (order.fulfillmentState === "EXCEPTION")
    return { text: "No vouchers", variant: "destructive" }
  if (order.fulfillmentState === "PENDING")
    return { text: "Paid, in progress", variant: "warning" }
  if (order.deliveryStatus === "FAILED")
    return { text: "Not delivered", variant: "destructive" }
  return { text: "Complete", variant: "success" }
}

const delivery: Record<DeliveryStatus, string> = {
  NOT_STARTED: "not sent",
  PENDING: "waiting",
  SUBMITTED: "sent",
  DELIVERED: "delivered",
  FAILED: "failed",
  UNKNOWN: "not confirmed",
  PARTIAL: "partly delivered",
}

/** "SMS delivered, email failed", or null before anything was sent. */
export function deliveryNote(order: Order): string | null {
  if (order.deliveryChannels.length === 0) return null
  return order.deliveryChannels
    .map(({ channel, status }, index) => {
      const name = channel === "SMS" ? "SMS" : index === 0 ? "Email" : "email"
      return `${name} ${delivery[status]}`
    })
    .join(", ")
}

const withdrawals: Record<WithdrawalState, Label> = {
  REQUESTED: { text: "Needs review", variant: "warning" },
  AWAITING_MANUAL_PAYMENT: { text: "Pay by hand", variant: "warning" },
  AWAITING_MERCHANT_OTP: { text: "Needs code", variant: "warning" },
  APPROVED: { text: "Approved", variant: "neutral" },
  SUBMITTED: { text: "With Paystack", variant: "neutral" },
  PENDING: { text: "With Paystack", variant: "neutral" },
  SUCCESS: { text: "Paid", variant: "success" },
  REJECTED: { text: "Rejected", variant: "neutral" },
  CANCELLED: { text: "Cancelled", variant: "neutral" },
  FAILED: { text: "Failed", variant: "destructive" },
  REVERSED: { text: "Returned", variant: "destructive" },
}

export function withdrawalLabel(state: WithdrawalState): Label {
  return withdrawals[state] ?? { text: state, variant: "neutral" }
}

export function refundLabel(state: RefundState): Label {
  if (state === "REQUESTED")
    return { text: "Needs approval", variant: "warning" }
  if (state === "SUCCESS") return { text: "Refunded", variant: "success" }
  if (state === "FAILED") return { text: "Failed", variant: "destructive" }
  if (state === "CANCELLED") return { text: "Cancelled", variant: "neutral" }
  return { text: "With Paystack", variant: "neutral" }
}

export function refundReason(reason: string): string {
  if (reason === "EXCESS_PAYMENT") return "Paid twice"
  if (reason === "UNFULFILLABLE_PAID_ORDER") return "No vouchers left"
  return reason
}

type Voucher = BatchDetail["vouchers"][number]

export function voucherLabel(voucher: Voucher): Label {
  if (voucher.disputeDisposition === "REPLACED")
    return { text: "Replaced", variant: "neutral" }
  if (voucher.disputeDisposition === "REFUNDED")
    return { text: "Refunded", variant: "neutral" }
  const labels: Record<Voucher["availability"], Label> = {
    AVAILABLE: { text: "In stock", variant: "success" },
    RESERVED: { text: "Reserved", variant: "warning" },
    SOLD: { text: "Sold", variant: "neutral" },
    QUARANTINED: { text: "Quarantined", variant: "destructive" },
    VOID: { text: "Off sale", variant: "neutral" },
  }
  return labels[voucher.availability]
}

/** What each check of the books means to the person reading it. */
export function checkText({ code, name, status, anomalyCount }: SystemCheck) {
  const text: Record<string, { fine: string; wrong: string }> = {
    WALLET_LEDGER_INTEGRITY: {
      fine: "Agent balances add up",
      wrong: `${count(anomalyCount, "agent balance")} below zero or overspent`,
    },
    INVENTORY_STOCK_CONSISTENCY: {
      fine: "Voucher stock adds up",
      wrong: `Stock does not add up for ${count(anomalyCount, "checker")}`,
    },
    ORDER_FULFILLMENT_ALLOCATIONS: {
      fine: "Every paid order has its vouchers",
      wrong: `${count(anomalyCount, "paid order")} without vouchers`,
    },
    OUTBOX_QUEUE_STUCK_WORK: {
      fine: "Messages and transfers go out on time",
      wrong: `${count(anomalyCount, "message or transfer", "messages or transfers")} more than 10 minutes late`,
    },
  }
  const known = text[code]
  if (!known) return name
  return status === "PASS" ? known.fine : known.wrong
}

/** Names in a sentence: "Ama", "Ama and Kofi", "Ama, Kofi and Esi". */
export function namesOf(agents: Array<{ name: string }>): string {
  const names = agents.map(({ name }) => name)
  const last = names.pop() ?? ""
  return names.length === 0 ? last : `${names.join(", ")} and ${last}`
}
