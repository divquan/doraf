import { type BadgeVariant } from "@workspace/ui/components/badge"

import { type AgentOrder, type WithdrawalState } from "@/lib/types"

interface Label {
  text: string
  variant: BadgeVariant
}

/** One status per order: the outcome that matters to the agent. */
export function orderLabel(order: AgentOrder): Label {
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
    return { text: "Being resolved", variant: "warning" }
  if (order.fulfillmentState === "PENDING")
    return { text: "Paid, sending", variant: "warning" }
  return { text: "Delivered", variant: "success" }
}

const withdrawals: Record<WithdrawalState, Label> = {
  REQUESTED: { text: "Waiting for review", variant: "warning" },
  APPROVED: { text: "Approved", variant: "warning" },
  AWAITING_MERCHANT_OTP: { text: "Approved", variant: "warning" },
  AWAITING_MANUAL_PAYMENT: { text: "Approved", variant: "warning" },
  SUBMITTED: { text: "On its way", variant: "warning" },
  PENDING: { text: "On its way", variant: "warning" },
  SUCCESS: { text: "Paid", variant: "success" },
  REJECTED: { text: "Rejected", variant: "destructive" },
  CANCELLED: { text: "Cancelled", variant: "neutral" },
  FAILED: { text: "Failed", variant: "destructive" },
  REVERSED: { text: "Returned", variant: "destructive" },
}

export function withdrawalLabel(state: WithdrawalState): Label {
  return withdrawals[state] ?? { text: state, variant: "neutral" }
}

const entries: Record<string, string> = {
  SALE_CREDIT: "Profit from a sale",
  SALE_REVERSAL_DEBIT: "Sale refunded",
  PAYOUT_DEBIT: "Withdrawal",
  PAYOUT_FEE_DEBIT: "Withdrawal fee",
  PAYOUT_COMPENSATION_CREDIT: "Withdrawal returned",
  ADJUSTMENT_CREDIT: "Correction",
  ADJUSTMENT_DEBIT: "Correction",
}

export function entryLabel(type: string, description: string): string {
  return entries[type] ?? description
}
