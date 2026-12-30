"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"
import { Wallet02Icon } from "@hugeicons/core-free-icons"

import { Alert } from "@workspace/ui/components/alert"
import { Badge } from "@workspace/ui/components/badge"
import { Button } from "@workspace/ui/components/button"
import { Card, Section } from "@workspace/ui/components/card"
import { Empty } from "@workspace/ui/components/empty"
import { List, ListRow } from "@workspace/ui/components/list"
import { Page, PageHeader } from "@workspace/ui/components/page"
import { Pagination } from "@workspace/ui/components/pagination"
import { Stat, StatGroup } from "@workspace/ui/components/stat"
import { dateTime, money, networkName } from "@workspace/ui/lib/format"

import { DestinationDialog } from "@/components/destination-dialog"
import { WithdrawDialog } from "@/components/withdraw-dialog"
import { entryLabel, withdrawalLabel } from "@/lib/labels"
import {
  type Agent,
  type Paged,
  type PayoutDestination,
  type WalletEntry,
  type WalletSummary,
  type Withdrawal,
} from "@/lib/types"
import { SMALLEST_DEBIT, withdrawalMinimum } from "@/lib/withdrawal"

const shownAtFirst = 5

/** A reason is for the agent when they were turned down or paid another way. */
const explained = (item: Withdrawal) =>
  item.state === "REJECTED" || item.payoutMethod === "MANUAL"

export function Earnings({
  agent,
  wallet,
  entries,
  withdrawals,
  destination,
  openWithdraw,
}: {
  agent: Agent
  wallet: WalletSummary
  entries: Paged<WalletEntry>
  withdrawals: Withdrawal[]
  destination: PayoutDestination | null
  openWithdraw: boolean
}) {
  const router = useRouter()
  const readOnly = agent.status === "SUSPENDED"
  const enough = BigInt(wallet.withdrawableMinor) >= SMALLEST_DEBIT
  const [account, setAccount] = useState(destination)
  // The withdrawal waits behind the account when there is none yet.
  const [open, setOpen] = useState<"withdraw" | "account" | null>(
    openWithdraw && enough && !readOnly
      ? destination
        ? "withdraw"
        : "account"
      : null
  )
  const [thenWithdraw, setThenWithdraw] = useState(open === "account")
  const [requested, setRequested] = useState(false)
  const [showAll, setShowAll] = useState(false)
  const shown = showAll ? withdrawals : withdrawals.slice(0, shownAtFirst)

  function withdraw() {
    setRequested(false)
    setThenWithdraw(!account)
    setOpen(account ? "withdraw" : "account")
  }

  return (
    <Page>
      <PageHeader
        actions={
          readOnly ? undefined : (
            <Button disabled={!enough} onClick={withdraw}>
              Withdraw
            </Button>
          )
        }
        title="Earnings"
      />

      {requested ? (
        <Alert title="We have your request" variant="success">
          We check it and then pay it to your Mobile Money. You can follow it
          below.
        </Alert>
      ) : null}
      {wallet.isNegative ? (
        <Alert title="Your balance is below zero" variant="warning">
          A sale you were paid for was refunded. Profit from new sales fills the
          gap first.
        </Alert>
      ) : null}

      <StatGroup of={3}>
        <Stat
          label="Ready to withdraw"
          note={enough ? undefined : withdrawalMinimum}
          value={money(wallet.withdrawableMinor)}
        />
        <Stat
          label="Being withdrawn"
          note="Set aside for your open requests"
          value={money(wallet.activeHoldsMinor)}
        />
        <Stat
          label="Balance"
          note="The two together"
          tone={wallet.isNegative ? "destructive" : undefined}
          value={money(wallet.ledgerBalanceMinor)}
        />
      </StatGroup>

      <Section
        action={
          readOnly ? undefined : (
            <Button
              onClick={() => {
                setThenWithdraw(false)
                setOpen("account")
              }}
              variant={account ? "outline" : "default"}
            >
              {account ? "Change" : "Add account"}
            </Button>
          )
        }
        description={
          account ? (
            <span className="tabular-nums">
              {networkName(account.network)}, {account.accountName},{" "}
              <span className="whitespace-nowrap">{account.phoneMask}</span>
            </span>
          ) : (
            "Add the Mobile Money account we should pay."
          )
        }
        title="Paid to"
      />

      {withdrawals.length > 0 ? (
        <Section title="Withdrawals">
          <Card flush>
            <List>
              {shown.map((item) => {
                const { text, variant } = withdrawalLabel(item.state)
                const network = networkName(item.network)
                return (
                  <ListRow
                    aside={<Badge variant={variant}>{text}</Badge>}
                    detail={
                      <>
                        <p className="tabular-nums">
                          {dateTime(item.requestedAt)} · {network}
                        </p>
                        {item.decisionReason && explained(item) ? (
                          <p className="text-pretty">{item.decisionReason}</p>
                        ) : null}
                        {item.manualReference ? (
                          <p>Reference: {item.manualReference}</p>
                        ) : null}
                      </>
                    }
                    key={item.id}
                    title={
                      <span className="tabular-nums">
                        {item.destinationMask}
                      </span>
                    }
                    value={money(item.netAmountMinor)}
                  />
                )
              })}
            </List>
            {withdrawals.length > shown.length ? (
              <div className="border-t p-3 text-center">
                <Button onClick={() => setShowAll(true)} variant="ghost">
                  Show all {withdrawals.length}
                </Button>
              </div>
            ) : null}
          </Card>
        </Section>
      ) : null}

      <Section title="Every change to your balance">
        <Card flush>
          {entries.items.length === 0 ? (
            <Empty icon={Wallet02Icon} title="Nothing yet">
              Your profit lands here as soon as a buyer has paid.
            </Empty>
          ) : (
            <List>
              {entries.items.map((entry) => (
                <ListRow
                  detail={
                    <p className="flex flex-wrap items-baseline gap-x-3">
                      <span className="tabular-nums">
                        {dateTime(entry.createdAt)}
                      </span>
                      {entry.orderReference ? (
                        <span className="font-mono text-xs">
                          {entry.orderReference.replace(/^Order /, "")}
                        </span>
                      ) : null}
                    </p>
                  }
                  key={entry.id}
                  title={entryLabel(entry.type, entry.description)}
                  value={money(entry.amountMinor, { sign: true })}
                />
              ))}
            </List>
          )}
          <Pagination
            href={(page) => `/earnings?page=${page}`}
            page={entries.pagination.currentPage}
            totalPages={entries.pagination.totalPages}
          />
        </Card>
      </Section>

      <DestinationDialog
        current={account}
        onOpenChange={(nowOpen) => setOpen(nowOpen ? "account" : null)}
        onSaved={(saved) => {
          setAccount(saved)
          setOpen(thenWithdraw ? "withdraw" : null)
          router.refresh()
        }}
        open={open === "account"}
        phoneMask={agent.phoneMask}
      />
      {account ? (
        <WithdrawDialog
          destination={account}
          onOpenChange={(nowOpen) => setOpen(nowOpen ? "withdraw" : null)}
          onRequested={() => {
            setOpen(null)
            setRequested(true)
            router.refresh()
          }}
          open={open === "withdraw"}
          phoneMask={agent.phoneMask}
          withdrawableMinor={wallet.withdrawableMinor}
        />
      ) : null}
    </Page>
  )
}
