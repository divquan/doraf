"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"
import { ReturnRequestIcon } from "@hugeicons/core-free-icons"

import { Alert } from "@workspace/ui/components/alert"
import { Badge } from "@workspace/ui/components/badge"
import { Button } from "@workspace/ui/components/button"
import { Card, Section } from "@workspace/ui/components/card"
import { Empty } from "@workspace/ui/components/empty"
import { List, ListRow } from "@workspace/ui/components/list"
import { dateTime, money } from "@workspace/ui/lib/format"
import { send } from "@workspace/ui/lib/request"

import { ActionDialog, useDialog } from "@/components/action-dialog"
import { refundLabel, refundReason } from "@/lib/labels"
import { type Refund, type UnfilledOrder } from "@/lib/types"

interface Decision {
  path: string
  title: string
  description: string
  confirm: string
  done: string
}

/** The two references someone needs to find the payment at Paystack. */
function References({ order, payment }: { order: string; payment?: string }) {
  return (
    <div className="flex flex-col gap-1 font-mono text-xs break-all text-muted-foreground">
      <p>{order}</p>
      {payment ? <p>{payment}</p> : null}
    </div>
  )
}

const open = (refund: Refund) =>
  refund.state === "REQUESTED" || refund.state === "FAILED"

export function Refunds({
  refunds,
  orders,
}: {
  refunds: Refund[]
  orders: UnfilledOrder[]
}) {
  const router = useRouter()
  const dialog = useDialog<Decision>()
  const [done, setDone] = useState<string | null>(null)
  const waiting = refunds.filter(open)
  const others = refunds.filter((refund) => !open(refund))

  function ask(decision: Decision) {
    setDone(null)
    dialog.show(decision)
  }

  function approve(refund: Refund) {
    const amount = money(refund.amountMinor)
    ask({
      path: `/api/refunds/${refund.id}`,
      title: `Send ${amount} back?`,
      description: `Paystack returns it to the buyer of order ${refund.order.publicReference}. This cannot be undone.`,
      confirm: `Refund ${amount}`,
      done: `Approved. ${amount} is on its way back to the buyer.`,
    })
  }

  function request(order: UnfilledOrder) {
    const amount = money(order.retailTotalMinor)
    ask({
      path: `/api/refunds/exceptions/${order.id}`,
      title: `Request a refund of ${amount}?`,
      description:
        "Nothing is sent yet. The refund then waits for approval on this page.",
      confirm: "Request refund",
      done: `Requested. The refund of ${amount} is waiting for approval.`,
    })
  }

  function row(refund: Refund) {
    const { text, variant } = refundLabel(refund.state)
    return (
      <ListRow
        aside={<Badge variant={variant}>{text}</Badge>}
        detail={
          <>
            <p className="tabular-nums">{dateTime(refund.requestedAt)}</p>
            {refund.lastError ? (
              <p className="text-pretty text-destructive">{refund.lastError}</p>
            ) : null}
          </>
        }
        key={refund.id}
        title={refundReason(refund.reason)}
        value={money(refund.amountMinor)}
      >
        <References
          order={refund.order.publicReference}
          payment={refund.paymentReference}
        />
        {open(refund) ? (
          <div>
            <Button onClick={() => approve(refund)} size="sm" variant="outline">
              {refund.state === "FAILED" ? "Try again" : "Approve"}
            </Button>
          </div>
        ) : null}
      </ListRow>
    )
  }

  return (
    <>
      {done ? <Alert variant="success">{done}</Alert> : null}
      {refunds.length === 0 && orders.length === 0 ? (
        <Card flush>
          <Empty icon={ReturnRequestIcon} title="Nothing to refund">
            Buyers who paid twice, or whose checker sold out while they paid,
            show up here.
          </Empty>
        </Card>
      ) : null}
      {orders.length > 0 ? (
        <Section
          description="The checker sold out while the buyer was paying."
          title="Paid, but no vouchers"
        >
          <Card flush>
            <List>
              {orders.map((order) => (
                <ListRow
                  detail={
                    <p className="tabular-nums">{dateTime(order.createdAt)}</p>
                  }
                  key={order.id}
                  title={`${order.quantity} × ${order.product.name}`}
                  value={money(order.retailTotalMinor)}
                >
                  <References
                    order={order.publicReference}
                    payment={order.paymentAttempts[0]?.providerReference}
                  />
                  <div>
                    <Button
                      onClick={() => request(order)}
                      size="sm"
                      variant="outline"
                    >
                      Request refund
                    </Button>
                  </div>
                </ListRow>
              ))}
            </List>
          </Card>
        </Section>
      ) : null}
      {waiting.length > 0 ? (
        <Section title="Waiting for approval">
          <Card flush>
            <List>{waiting.map(row)}</List>
          </Card>
        </Section>
      ) : null}
      {others.length > 0 ? (
        <Section title="Approved">
          <Card flush>
            <List>{others.map(row)}</List>
          </Card>
        </Section>
      ) : null}
      {dialog.subject ? (
        <ActionDialog
          confirm={dialog.subject.confirm}
          description={dialog.subject.description}
          onClose={dialog.close}
          onConfirm={async (reason) => {
            if (!dialog.subject) return
            await send(dialog.subject.path, { body: { reason } })
            setDone(dialog.subject.done)
            dialog.close()
            router.refresh()
          }}
          open={dialog.open}
          reason={{ least: 3 }}
          title={dialog.subject.title}
        />
      ) : null}
    </>
  )
}
