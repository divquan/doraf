"use client"

import { useCallback, useEffect, useMemo, useState } from "react"

import {
  type CheckoutReveal,
  type CreatedOrder,
  type OrderStatus,
  type StorefrontProduct,
} from "./types"

export interface DeliveryDetails {
  phone: string
  phoneAgain: string
  email: string
  emailAgain: string
}

/** What the buyer is looking at once an order exists. */
export type PaymentPhase =
  /** The Paystack window is open or can be reopened. */
  | "waiting"
  /** Paystack has no final answer yet. Paying again would be a mistake. */
  | "checking"
  /** The attempt ended without money moving. */
  | "failed"
  | "paid"

const PAID = ["PAID", "SUCCESS"]
const DELIVERED = ["COMPLETE", "DELIVERED", "FULFILLED"]
const ENDED = ["FAILED", "ABANDONED"]

function phaseOf(status: OrderStatus | null): PaymentPhase {
  const order = status?.paymentState?.toUpperCase() ?? ""
  const attempt = status?.payment?.state?.toUpperCase() ?? ""
  if (PAID.includes(order) || PAID.includes(attempt)) return "paid"
  if (ENDED.includes(attempt)) return "failed"
  if (attempt === "RECONCILING") return "checking"
  return "waiting"
}

export function normalizePhone(value: string): string {
  const digits = value.replace(/[^0-9]/g, "")
  return digits.startsWith("0") ? `233${digits.slice(1)}` : digits
}

async function readJson<T>(response: Response, fallback: string): Promise<T> {
  const body = (await response.json().catch(() => ({}))) as {
    message?: string | string[]
  }
  if (!response.ok) {
    const { message } = body
    throw new Error(
      Array.isArray(message) ? message.join(". ") : (message ?? fallback)
    )
  }
  return body as T
}

/**
 * The life of one order in the buyer's browser: reserve, pay in the Paystack
 * window, follow the result, and fetch the codes.
 */
export function useCheckout({
  webSalesId,
  product,
  quantity,
  details,
  open,
}: {
  webSalesId: string
  product: StorefrontProduct
  quantity: number
  details: DeliveryDetails
  open: boolean
}) {
  const [order, setOrder] = useState<CreatedOrder | null>(null)
  const [status, setStatus] = useState<OrderStatus | null>(null)
  const [reveal, setReveal] = useState<CheckoutReveal | null>(null)
  const [revealAttempt, setRevealAttempt] = useState(0)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // One key per order. A retry or a double press reuses the reservation; a new
  // session or a changed order never does.
  const [session, setSession] = useState(() => crypto.randomUUID())
  const idempotencyKey = useMemo(
    () => `${session}:${product.id}:${quantity}:${details.phone.trim()}`,
    [session, product.id, quantity, details.phone]
  )

  const reference = order?.orderReference
  const token = order?.checkoutAccessToken
  const phase = phaseOf(status)
  const delivered = DELIVERED.includes(
    status?.fulfillmentState?.toUpperCase() ?? ""
  )

  // Follow the order until the codes are on screen.
  const settled = Boolean(reveal)
  useEffect(() => {
    if (!reference || !open || settled) return
    const controller = new AbortController()
    async function refresh() {
      try {
        const response = await fetch(
          `/api/checkout/${webSalesId}/${reference}`,
          { cache: "no-store", signal: controller.signal }
        )
        if (response.ok) setStatus((await response.json()) as OrderStatus)
      } catch {
        // The next tick asks again.
      }
    }
    void refresh()
    const timer = window.setInterval(() => void refresh(), 5_000)
    return () => {
      window.clearInterval(timer)
      controller.abort()
    }
  }, [open, reference, settled, webSalesId])

  // Fetch the codes once, as soon as they are allocated.
  useEffect(() => {
    if (!reference || !token || !delivered || settled) return
    const controller = new AbortController()
    async function fetchCodes() {
      try {
        const response = await fetch(
          `/api/checkout/${webSalesId}/${reference}/reveal`,
          {
            method: "POST",
            headers: { "x-checkout-token": token! },
            cache: "no-store",
            signal: controller.signal,
          }
        )
        if (response.ok) {
          setReveal((await response.json()) as CheckoutReveal)
          return
        }
        setError(
          response.status === 429
            ? "Too many tries. Wait a minute, then load the codes again."
            : "The codes are not ready yet. Load them again in a moment."
        )
      } catch {
        if (!controller.signal.aborted) {
          setError("The codes could not be loaded. Check your connection.")
        }
      }
    }
    void fetchCodes()
    return () => controller.abort()
  }, [delivered, reference, revealAttempt, settled, token, webSalesId])

  const run = useCallback(
    async (action: () => Promise<void>, fallback: string) => {
      setPending(true)
      setError(null)
      try {
        await action()
      } catch (caught) {
        setError(caught instanceof Error ? caught.message : fallback)
      } finally {
        setPending(false)
      }
    },
    []
  )

  const verify = useCallback(
    (target: CreatedOrder) =>
      run(async () => {
        const response = await fetch(
          `/api/checkout/${webSalesId}/${target.orderReference}`,
          {
            method: "POST",
            headers: { "x-checkout-token": target.checkoutAccessToken },
          }
        )
        setStatus(
          await readJson<OrderStatus>(
            response,
            "The payment could not be checked. Try again in a moment."
          )
        )
      }, "The payment could not be checked. Try again in a moment."),
    [run, webSalesId]
  )

  /** False when Paystack's script or its access code is not there yet. */
  const openWindow = useCallback(
    (target: CreatedOrder): boolean => {
      if (!target.payment.accessCode || !window.PaystackPop) return false
      new window.PaystackPop().resumeTransaction(target.payment.accessCode, {
        // Only a hint to look now instead of in five seconds: the server asks
        // Paystack itself.
        onSuccess: () => void verify(target),
      })
      return true
    },
    [verify]
  )

  const phone = details.phone.trim()
  const reserve = () =>
    run(async () => {
      const response = await fetch(`/api/checkout/${webSalesId}`, {
        method: "POST",
        headers: {
          "content-type": "application/json",
          "idempotency-key": idempotencyKey,
        },
        body: JSON.stringify({
          productId: product.id,
          quantity,
          deliveryPhone: phone,
          deliveryPhoneConfirmation: details.phoneAgain.trim(),
          deliveryEmail: details.email.trim() || undefined,
          deliveryEmailConfirmation: details.emailAgain.trim() || undefined,
        }),
      })
      const created = await readJson<CreatedOrder>(
        response,
        "The order could not be placed. Try again."
      )
      setOrder(created)
      openWindow(created)
    }, "The order could not be placed. Try again.")

  const retry = () =>
    run(async () => {
      if (!order) return
      const response = await fetch(
        `/api/checkout/${webSalesId}/${order.orderReference}/retry`,
        {
          method: "POST",
          headers: {
            "content-type": "application/json",
            "idempotency-key": `${session}:retry:${crypto.randomUUID()}`,
            "x-checkout-token": order.checkoutAccessToken,
          },
          body: "{}",
        }
      )
      const retried = await readJson<CreatedOrder>(
        response,
        "The payment could not be started again."
      )
      setOrder(retried)
      setStatus(null)
      openWindow(retried)
    }, "The payment could not be started again.")

  return {
    order,
    phase,
    reveal,
    /** Paid, but the order needs a person at Dashchecker. */
    needsAttention: status?.fulfillmentState?.toUpperCase() === "EXCEPTION",
    pending,
    error,
    clearError: () => setError(null),
    reserve,
    retry,
    checkNow: () => (order ? verify(order) : undefined),
    reopenWindow: () => {
      setError(null)
      if (order && !openWindow(order)) {
        setError("The payment window is still loading. Try again in a moment.")
      }
    },
    loadCodesAgain: () => {
      setError(null)
      setRevealAttempt((attempt) => attempt + 1)
    },
    /** Forget this order. The next one gets its own key. */
    startOver: () => {
      setOrder(null)
      setStatus(null)
      setReveal(null)
      setRevealAttempt(0)
      setError(null)
      setSession(crypto.randomUUID())
    },
  }
}
