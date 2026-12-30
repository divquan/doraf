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

import { deliveryNote, orderLabel } from "@/lib/labels"
import { type Order, type Paged } from "@/lib/types"

function Status({ order }: { order: Order }) {
  const { text, variant } = orderLabel(order)
  return <Badge variant={variant}>{text}</Badge>
}

const what = (order: Order) => `${order.quantity} × ${order.productName}`

const kept = (order: Order) =>
  BigInt(order.retailTotalMinor) - BigInt(order.agentProfitTotalMinor)

/** All orders, or one agent's when `agentId` is given. */
export function OrdersList({
  orders,
  agentId,
}: {
  orders: Paged<Order>
  agentId?: string
}) {
  const { items, pagination } = orders
  const everyone = agentId === undefined
  if (items.length === 0) {
    return (
      <Card flush>
        <Empty icon={ShoppingBag01Icon} title="No orders yet">
          {everyone
            ? "Orders from every agent's store show up here."
            : "Orders through this agent's store show up here."}
        </Empty>
      </Card>
    )
  }
  return (
    <Card flush>
      <div className="hidden lg:block">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Checker</TableHead>
              {everyone ? <TableHead>Agent</TableHead> : null}
              <TableHead>Buyer</TableHead>
              <TableHead>Status</TableHead>
              <TableHead numeric>Price</TableHead>
              {everyone ? null : (
                <>
                  <TableHead numeric>To agent</TableHead>
                  <TableHead numeric>Kept</TableHead>
                </>
              )}
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((order) => (
              <TableRow key={order.id}>
                <TableCell>
                  <p className="font-medium">{what(order)}</p>
                  <p className="text-muted-foreground tabular-nums">
                    {dateTime(order.createdAt)}
                  </p>
                </TableCell>
                {everyone ? (
                  <TableCell className="whitespace-nowrap">
                    <p>{order.agentName}</p>
                    <p className="text-muted-foreground">
                      {money(order.agentProfitTotalMinor)} to agent
                    </p>
                  </TableCell>
                ) : null}
                <TableCell>
                  <p className="whitespace-nowrap tabular-nums">
                    {order.deliveryPhoneMask}
                  </p>
                  <p className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                    {order.publicReference}
                  </p>
                </TableCell>
                <TableCell>
                  <div className="flex flex-col gap-1">
                    <Status order={order} />
                    <span className="text-xs whitespace-nowrap text-muted-foreground">
                      {deliveryNote(order)}
                    </span>
                  </div>
                </TableCell>
                <TableCell numeric>
                  <p className="font-medium">{money(order.retailTotalMinor)}</p>
                  {everyone ? (
                    <p className="text-muted-foreground">
                      {money(kept(order))} kept
                    </p>
                  ) : null}
                </TableCell>
                {everyone ? null : (
                  <>
                    <TableCell numeric>
                      {money(order.agentProfitTotalMinor)}
                    </TableCell>
                    <TableCell numeric>{money(kept(order))}</TableCell>
                  </>
                )}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <List className="lg:hidden">
        {items.map((order) => (
          <ListRow
            aside={<Status order={order} />}
            detail={
              <>
                {everyone ? <p>{order.agentName}</p> : null}
                <p className="tabular-nums">{dateTime(order.createdAt)}</p>
                <p className="tabular-nums">{order.deliveryPhoneMask}</p>
              </>
            }
            key={order.id}
            title={what(order)}
            value={money(order.retailTotalMinor)}
          >
            <div className="flex flex-col gap-1 text-xs text-muted-foreground">
              <p>
                {money(order.agentProfitTotalMinor)} to agent,{" "}
                {money(kept(order))} kept
              </p>
              {deliveryNote(order) ? <p>{deliveryNote(order)}</p> : null}
              <p className="font-mono">{order.publicReference}</p>
            </div>
          </ListRow>
        ))}
      </List>
      <Pagination
        href={(page) =>
          everyone ? `/orders?page=${page}` : `/agents/${agentId}?page=${page}`
        }
        page={pagination.currentPage}
        totalPages={pagination.totalPages}
      />
    </Card>
  )
}
