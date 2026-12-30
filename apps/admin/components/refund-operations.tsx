"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"
import { ReturnRequestIcon } from "@hugeicons/core-free-icons"
import { HugeiconsIcon } from "@hugeicons/react"
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@workspace/ui/components/alert"
import { Badge } from "@workspace/ui/components/badge"
import { Button } from "@workspace/ui/components/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@workspace/ui/components/card"
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogPopup,
  DialogTitle,
} from "@workspace/ui/components/dialog"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@workspace/ui/components/empty"
import {
  Field,
  FieldDescription,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input } from "@workspace/ui/components/input"
import { Spinner } from "@workspace/ui/components/spinner"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@workspace/ui/components/table"
import { readJson } from "@/lib/client-api"
import { formatDateTime, formatMoney } from "@/lib/format"

type RefundState =
  | "REQUESTED"
  | "APPROVED"
  | "SUBMITTING"
  | "SUBMITTED"
  | "PENDING"
  | "SUCCESS"
  | "FAILED"

export interface AdminRefund {
  id: string
  amountMinor: string
  currency: string
  reason: string
  state: RefundState
  requestedAt: string
  updatedAt: string
  lastError: string | null
  paymentReference: string
  order: { publicReference: string }
}

/** A paid order that got no vouchers, because they had sold out. */
export interface OrderWithoutVouchers {
  id: string
  publicReference: string
  quantity: number
  currency: string
  retailTotalMinor: string
  createdAt: string
  product: { code: string; name: string }
  paymentAttempts: Array<{ providerReference: string }>
}

/** What an administrator is about to do, and what to ask them first. */
interface PendingAction {
  path: string
  title: string
  description: string
  button: string
  done: string
}

export function RefundOperations({
  refunds,
  orders,
}: {
  refunds: AdminRefund[]
  orders: OrderWithoutVouchers[]
}) {
  const router = useRouter()
  const [action, setAction] = useState<PendingAction | null>(null)
  const [reason, setReason] = useState("")
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState<string | null>(null)

  const waiting = refunds.filter(needsApproval)
  const others = refunds.filter((refund) => !needsApproval(refund))

  function ask(next: PendingAction) {
    setReason("")
    setError(null)
    setDone(null)
    setAction(next)
  }

  async function confirm(event: React.FormEvent) {
    event.preventDefault()
    if (!action) return
    setPending(true)
    setError(null)
    try {
      await readJson(
        await fetch(action.path, {
          method: "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify({ reason: reason.trim() }),
        })
      )
      setDone(action.done)
      setAction(null)
      router.refresh()
    } catch (cause) {
      setError(
        cause instanceof Error
          ? cause.message
          : "The action could not be completed"
      )
    } finally {
      setPending(false)
    }
  }

  function approve(refund: AdminRefund) {
    const amount = formatMoney(refund.amountMinor, refund.currency)
    const again = refund.state === "FAILED"
    ask({
      path: `/api/refunds/${refund.id}`,
      title: again ? "Try this refund again?" : "Approve this refund?",
      description: `Paystack will return ${amount} to the buyer of order ${refund.order.publicReference}. This cannot be undone.`,
      button: again ? "Try again" : "Approve refund",
      done: `The refund of ${amount} was approved and is on its way to Paystack.`,
    })
  }

  function requestRefund(order: OrderWithoutVouchers) {
    const amount = formatMoney(order.retailTotalMinor, order.currency)
    ask({
      path: `/api/refunds/exceptions/${order.id}`,
      title: "Request a refund for this order?",
      description: `This asks for ${amount} to go back to the buyer. The refund then waits for approval on this page.`,
      button: "Request refund",
      done: `A refund of ${amount} was requested. It is now waiting for approval.`,
    })
  }

  return (
    <div className="flex flex-col gap-6">
      {done ? (
        <Alert role="status">
          <AlertTitle>Done</AlertTitle>
          <AlertDescription>{done}</AlertDescription>
        </Alert>
      ) : null}

      <Section
        count={orders.length}
        description="The buyer paid, but there were no vouchers left. Request a refund to return their money."
        emptyText="Paid orders that could not be filled will appear here."
        title="Paid orders without vouchers"
      >
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Order</TableHead>
              <TableHead>Placed</TableHead>
              <TableHead>Checker</TableHead>
              <TableHead className="text-right">Paid</TableHead>
              <TableHead className="text-right">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {orders.map((order) => (
              <TableRow key={order.id}>
                <TableCell>
                  <Reference
                    order={order.publicReference}
                    payment={order.paymentAttempts[0]?.providerReference}
                  />
                </TableCell>
                <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                  {formatDateTime(order.createdAt)}
                </TableCell>
                <TableCell>
                  {order.quantity} × {order.product.name}
                </TableCell>
                <TableCell className="text-right font-mono font-semibold whitespace-nowrap">
                  {formatMoney(order.retailTotalMinor, order.currency)}
                </TableCell>
                <TableCell className="text-right">
                  <Button
                    onClick={() => requestRefund(order)}
                    size="sm"
                    type="button"
                  >
                    Request refund
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </Section>

      <Section
        count={waiting.length}
        description="New refunds, and refunds that failed and can be tried again."
        emptyText="Refunds that need a decision will appear here."
        title="Waiting for approval"
      >
        <RefundTable onApprove={approve} refunds={waiting} />
      </Section>

      <Section
        count={others.length}
        description="Refunds that were approved, latest first."
        emptyText="Approved refunds will appear here."
        title="Approved refunds"
      >
        <RefundTable refunds={others} />
      </Section>

      <Dialog
        onOpenChange={(open) => {
          if (!open && !pending) setAction(null)
        }}
        open={action !== null}
      >
        <DialogPopup>
          <form className="flex flex-col gap-4" onSubmit={confirm}>
            <DialogHeader>
              <DialogTitle>{action?.title}</DialogTitle>
              <DialogDescription>{action?.description}</DialogDescription>
            </DialogHeader>
            {error ? (
              <Alert variant="destructive">
                <AlertTitle>Not completed</AlertTitle>
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            ) : null}
            <Field>
              <FieldLabel htmlFor="refund-reason">Reason</FieldLabel>
              <Input
                id="refund-reason"
                maxLength={500}
                minLength={3}
                onChange={(event) => setReason(event.target.value)}
                value={reason}
              />
              <FieldDescription>
                This reason is written to the audit history.
              </FieldDescription>
            </Field>
            <DialogFooter>
              <Button
                disabled={pending}
                onClick={() => setAction(null)}
                type="button"
                variant="outline"
              >
                Cancel
              </Button>
              <Button
                disabled={pending || reason.trim().length < 3}
                type="submit"
              >
                {pending ? <Spinner data-icon="inline-start" /> : null}
                {action?.button}
              </Button>
            </DialogFooter>
          </form>
        </DialogPopup>
      </Dialog>
    </div>
  )
}

function Section({
  title,
  description,
  count,
  emptyText,
  children,
}: {
  title: string
  description: string
  count: number
  emptyText: string
  children: React.ReactNode
}) {
  return (
    <Card>
      <CardHeader>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <CardTitle>{title}</CardTitle>
            <CardDescription>{description}</CardDescription>
          </div>
          <Badge variant="outline">{count}</Badge>
        </div>
      </CardHeader>
      <CardContent>
        {count === 0 ? (
          <Empty className="min-h-32 border">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <HugeiconsIcon icon={ReturnRequestIcon} />
              </EmptyMedia>
              <EmptyTitle>Nothing here</EmptyTitle>
              <EmptyDescription>{emptyText}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <div className="overflow-x-auto rounded-lg border">{children}</div>
        )}
      </CardContent>
    </Card>
  )
}

function RefundTable({
  refunds,
  onApprove,
}: {
  refunds: AdminRefund[]
  onApprove?: (refund: AdminRefund) => void
}) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Order</TableHead>
          <TableHead>Requested</TableHead>
          <TableHead>Why</TableHead>
          <TableHead className="text-right">Amount</TableHead>
          <TableHead>Status</TableHead>
          {onApprove ? (
            <TableHead className="text-right">Actions</TableHead>
          ) : null}
        </TableRow>
      </TableHeader>
      <TableBody>
        {refunds.map((refund) => (
          <TableRow key={refund.id}>
            <TableCell>
              <Reference
                order={refund.order.publicReference}
                payment={refund.paymentReference}
              />
            </TableCell>
            <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
              {formatDateTime(refund.requestedAt)}
            </TableCell>
            <TableCell>{reasonLabel(refund.reason)}</TableCell>
            <TableCell className="text-right font-mono font-semibold whitespace-nowrap">
              {formatMoney(refund.amountMinor, refund.currency)}
            </TableCell>
            <TableCell>
              <Badge
                variant={
                  refund.state === "FAILED"
                    ? "destructive"
                    : refund.state === "SUCCESS"
                      ? "secondary"
                      : "outline"
                }
              >
                {stateLabel(refund.state)}
              </Badge>
              {refund.lastError ? (
                <p className="mt-1 max-w-64 text-xs whitespace-normal text-muted-foreground">
                  {refund.lastError}
                </p>
              ) : null}
            </TableCell>
            {onApprove ? (
              <TableCell className="text-right">
                <Button
                  onClick={() => onApprove(refund)}
                  size="sm"
                  type="button"
                >
                  {refund.state === "FAILED" ? "Try again" : "Approve"}
                </Button>
              </TableCell>
            ) : null}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

function Reference({ order, payment }: { order: string; payment?: string }) {
  return (
    <div className="max-w-52 font-mono break-all whitespace-normal">
      <p className="text-xs font-medium">{order}</p>
      {payment ? (
        <p className="text-[11px] text-muted-foreground">{payment}</p>
      ) : null}
    </div>
  )
}

function needsApproval(refund: AdminRefund) {
  return refund.state === "REQUESTED" || refund.state === "FAILED"
}

function reasonLabel(reason: string) {
  return reason === "EXCESS_PAYMENT"
    ? "Paid twice"
    : reason === "UNFULFILLABLE_PAID_ORDER"
      ? "No vouchers left"
      : reason
}

function stateLabel(state: RefundState) {
  return state === "REQUESTED"
    ? "Approval required"
    : state === "SUCCESS"
      ? "Refunded"
      : state === "FAILED"
        ? "Failed"
        : "Processing"
}
