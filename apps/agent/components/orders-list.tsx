import { ShoppingBag01Icon } from "@hugeicons/core-free-icons"

import { Badge } from "@workspace/ui/components/badge"
import { Card } from "@workspace/ui/components/card"
import { Empty } from "@workspace/ui/components/empty"
import { List, ListRow } from "@workspace/ui/components/list"
import { Pagination } from "@workspace/ui/components/pagination"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@workspace/ui/components/table"
import { dateTime, money } from "@workspace/ui/lib/format"

import { orderLabel } from "@/lib/labels"
import { type AgentOrder, type PageInfo } from "@/lib/types"

function Status({ order }: { order: AgentOrder }) {
  const { text, variant } = orderLabel(order)
  return <Badge variant={variant}>{text}</Badge>
}

/** What the agent earned. Nothing yet when unpaid, nothing left when refunded. */
function profit(order: AgentOrder): string {
  return order.paymentState === "UNPAID" ||
    order.paymentState === "FULLY_REFUNDED"
    ? "–"
    : money(order.agentProfitTotalMinor, { sign: true })
}

const what = (order: AgentOrder) => `${order.quantity} × ${order.productName}`

export function OrdersList({
  orders,
  pagination,
}: {
  orders: AgentOrder[]
  pagination?: PageInfo
}) {
  if (orders.length === 0) {
    return (
      <Card flush>
        <Empty icon={ShoppingBag01Icon} title="No orders yet">
          Share your store link. Every order through it shows up here.
        </Empty>
      </Card>
    )
  }
  return (
    <Card flush>
      <div className="hidden md:block">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Checker</TableHead>
              <TableHead>Buyer</TableHead>
              <TableHead>Status</TableHead>
              <TableHead numeric>Price</TableHead>
              <TableHead numeric>Your profit</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {orders.map((order) => (
              <TableRow key={order.id}>
                <TableCell>
                  <p className="font-medium">{what(order)}</p>
                  <p className="text-muted-foreground tabular-nums">
                    {dateTime(order.createdAt)}
                  </p>
                </TableCell>
                <TableCell>
                  <p className="tabular-nums">{order.deliveryPhoneMask}</p>
                  <p className="font-mono text-xs text-muted-foreground">
                    {order.publicReference}
                  </p>
                </TableCell>
                <TableCell>
                  <Status order={order} />
                </TableCell>
                <TableCell numeric>{money(order.retailTotalMinor)}</TableCell>
                <TableCell className="font-medium" numeric>
                  {profit(order)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <List className="md:hidden">
        {orders.map((order) => (
          <ListRow
            aside={<Status order={order} />}
            detail={
              <>
                <p className="tabular-nums">{dateTime(order.createdAt)}</p>
                <p className="tabular-nums">{order.deliveryPhoneMask}</p>
              </>
            }
            key={order.id}
            title={what(order)}
            value={profit(order)}
          >
            <p className="font-mono text-xs text-muted-foreground">
              {order.publicReference}
            </p>
          </ListRow>
        ))}
      </List>
      {pagination ? (
        <Pagination
          href={(page) => `/orders?page=${page}`}
          page={pagination.currentPage}
          totalPages={pagination.totalPages}
        />
      ) : null}
    </Card>
  )
}
