"use client"

import { type FormEvent, useRef, useState } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { Cancel01Icon, PlusSignIcon } from "@hugeicons/core-free-icons"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import { Card, Section } from "@workspace/ui/components/card"
import { Checkbox } from "@workspace/ui/components/checkbox"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Icon } from "@workspace/ui/components/icon"
import { Input, MoneyInput } from "@workspace/ui/components/input"
import { Detail, DetailList } from "@workspace/ui/components/list"
import {
  NativeSelect,
  NativeSelectOption,
} from "@workspace/ui/components/native-select"
import { Steps } from "@workspace/ui/components/steps"
import { count, dateOnly, money, parseCedis } from "@workspace/ui/lib/format"
import { messageOf, send } from "@workspace/ui/lib/request"
import { useLeaveWarning } from "@workspace/ui/lib/use-leave-warning"

import { type AgentChoice, TestAgents } from "@/components/test-agents"
import { namesOf } from "@/lib/labels"

interface Entry {
  key: number
  serialNumber: string
  pin: string
}

interface Problem {
  rowNumber: number
  field: "csv" | "serial_number" | "pin"
  code: string
  message: string
}

/** The API numbers rows like a sheet with a heading, so the first is 2. */
const FIRST_ROW = 2

function explain({ code, message }: Problem): string {
  const other = /row (\d+)/.exec(message)
  const number = other ? Number(other[1]) - FIRST_ROW + 1 : 0
  if (code === "DUPLICATE_SERIAL_IN_FILE" || code === "DUPLICATE_PIN_IN_FILE")
    return `Same as voucher ${number}.`
  if (code === "INVALID_SERIAL") return "Letters and digits only."
  if (code === "INVALID_PIN") return "A PIN has 12 digits."
  if (code === "SERIAL_ALREADY_EXISTS" || code === "PIN_ALREADY_EXISTS")
    return "Already in stock."
  return message
}

const empty = {
  vendorName: "",
  vendorReference: "",
  acquisitionDate: "",
  cost: "",
  reason: "",
}

/** Enter a batch, have it checked, look it over, and add it as a whole. */
export function AddVouchers({
  agents,
  products,
}: {
  agents: AgentChoice[]
  products: Array<{ id: string; name: string }>
}) {
  const router = useRouter()
  const nextKey = useRef(2)
  const [productId, setProductId] = useState(products[0]?.id ?? "")
  const [source, setSource] = useState(empty)
  const [isTest, setIsTest] = useState(false)
  const [testAgentIds, setTestAgentIds] = useState<string[]>([])
  const [entries, setEntries] = useState<Entry[]>([
    { key: 1, serialNumber: "", pin: "" },
  ])
  const [step, setStep] = useState<"enter" | "review" | "done">("enter")
  const [problems, setProblems] = useState<Problem[]>([])
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)
  const [added, setAdded] = useState(0)

  const cost = parseCedis(source.cost)
  const product = products.find((candidate) => candidate.id === productId)
  const testAgents = agents.filter(({ id }) => testAgentIds.includes(id))
  const typed = entries.some((entry) => entry.serialNumber || entry.pin)
  useLeaveWarning(typed && step !== "done")

  const complete =
    productId !== "" &&
    cost !== null &&
    source.vendorName.trim() !== "" &&
    source.vendorReference.trim() !== "" &&
    source.acquisitionDate !== "" &&
    source.reason.trim().length >= 5 &&
    (!isTest || testAgentIds.length > 0) &&
    entries.every((entry) => entry.serialNumber.trim() && entry.pin.trim())

  const vouchers = entries.map((entry) => ({
    serialNumber: entry.serialNumber.trim(),
    pin: entry.pin.trim(),
  }))

  function change(key: number, values: Partial<Entry>) {
    setProblems([])
    setEntries((current) =>
      current.map((entry) =>
        entry.key === key ? { ...entry, ...values } : entry
      )
    )
  }

  async function run(action: () => Promise<void>) {
    setPending(true)
    setError(null)
    try {
      await action()
    } catch (cause) {
      setError(messageOf(cause))
    } finally {
      setPending(false)
    }
  }

  function check(event: FormEvent) {
    event.preventDefault()
    void run(async () => {
      const result = await send<{ valid: boolean; errors?: Problem[] }>(
        "/api/inventory",
        { body: { action: "preview", productId, entries: vouchers } }
      )
      setProblems(result.errors ?? [])
      if (result.valid) {
        setStep("review")
        window.scrollTo({ top: 0 })
      }
    })
  }

  function add() {
    void run(async () => {
      const result = await send<{ importedVoucherCount?: number }>(
        "/api/inventory",
        {
          body: {
            action: "commit",
            productId,
            vendorName: source.vendorName.trim(),
            vendorReference: source.vendorReference.trim(),
            acquisitionDate: source.acquisitionDate,
            unitAcquisitionCostMinor: String(cost),
            reason: source.reason.trim(),
            ...(isTest ? { testAgentIds } : {}),
            entries: vouchers,
          },
        }
      )
      setAdded(result.importedVoucherCount ?? vouchers.length)
      setEntries([{ key: (nextKey.current += 1), serialNumber: "", pin: "" }])
      setSource(empty)
      setStep("done")
      router.refresh()
    })
  }

  if (step === "done") {
    return (
      <Card>
        <Alert title={`${count(added, "voucher")} added`} variant="success">
          {isTest
            ? `${namesOf(testAgents)} can now sell them for testing.`
            : `${product?.name} is in stock.`}{" "}
          The serial numbers and PINs are stored encrypted, and are not shown
          here again.
        </Alert>
        <div className="flex flex-wrap gap-2">
          <Button render={<Link href="/inventory" />}>Back to inventory</Button>
          <Button onClick={() => setStep("enter")} variant="outline">
            Add more
          </Button>
        </div>
      </Card>
    )
  }

  const steps = (
    <Steps
      current={step === "enter" ? 0 : 1}
      steps={["Enter vouchers", "Check and add"]}
    />
  )
  const failed = error ? <Alert variant="destructive">{error}</Alert> : null

  if (step === "review") {
    return (
      <>
        {steps}
        <Card>
          {failed}
          <DetailList>
            <Detail label="Checker">{product?.name}</Detail>
            <Detail label="Vouchers">
              {vouchers.length.toLocaleString("en-US")}
            </Detail>
            {isTest ? (
              <Detail label="For testing, sold only by">
                {namesOf(testAgents)}
              </Detail>
            ) : null}
            <Detail label="Supplier">{source.vendorName}</Detail>
            <Detail label="Reference">{source.vendorReference}</Detail>
            <Detail label="Bought on">
              {dateOnly(source.acquisitionDate)}
            </Detail>
            <Detail label="Cost">
              {money((cost ?? 0) * vouchers.length)}
              <span className="font-normal text-muted-foreground">
                {" "}
                ({money(cost ?? 0)} each)
              </span>
            </Detail>
          </DetailList>
          <p className="text-pretty text-muted-foreground">
            Every voucher passed the check.{" "}
            {isTest
              ? `As soon as you add them, buyers in the chosen ${testAgents.length === 1 ? "store" : "stores"} pay as usual and get these vouchers, and no normal ones of this checker, even while it is not on sale. They can never become normal stock.`
              : "They go on sale in every store as soon as you add them."}{" "}
            You can take the unsold ones off sale later.
          </p>
          <div className="flex flex-wrap gap-2">
            <Button onClick={add} pending={pending}>
              Add {count(vouchers.length, "voucher")}
            </Button>
            <Button
              disabled={pending}
              onClick={() => setStep("enter")}
              variant="outline"
            >
              Go back
            </Button>
          </div>
        </Card>
      </>
    )
  }

  const text = (name: keyof typeof empty) => ({
    id: name,
    value: source[name],
    onChange: (event: React.ChangeEvent<HTMLInputElement>) =>
      setSource((current) => ({ ...current, [name]: event.target.value })),
  })

  return (
    <>
      {steps}
      <form className="flex flex-col gap-8" onSubmit={check}>
        <Section title="Where they come from">
          <Card>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field className="sm:col-span-2">
                <FieldLabel htmlFor="product">Checker</FieldLabel>
                <NativeSelect
                  id="product"
                  onChange={(event) => setProductId(event.target.value)}
                  value={productId}
                >
                  {products.map(({ id, name }) => (
                    <NativeSelectOption key={id} value={id}>
                      {name}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              </Field>
              <Field>
                <FieldLabel htmlFor="vendorName">Supplier</FieldLabel>
                <Input autoComplete="off" {...text("vendorName")} />
              </Field>
              <Field>
                <FieldLabel htmlFor="vendorReference">
                  Invoice or reference
                </FieldLabel>
                <Input autoComplete="off" {...text("vendorReference")} />
              </Field>
              <Field>
                <FieldLabel htmlFor="acquisitionDate">Bought on</FieldLabel>
                <Input type="date" {...text("acquisitionDate")} />
              </Field>
              <Field>
                <FieldLabel htmlFor="cost">Cost per voucher</FieldLabel>
                <MoneyInput
                  aria-invalid={source.cost.trim() !== "" && cost === null}
                  {...text("cost")}
                />
              </Field>
              <Field className="sm:col-span-2">
                <FieldLabel htmlFor="reason">Reason</FieldLabel>
                <Input
                  aria-describedby="reason-help"
                  autoComplete="off"
                  {...text("reason")}
                />
                <FieldDescription id="reason-help">
                  Kept in the audit history.
                </FieldDescription>
              </Field>
            </div>
          </Card>
        </Section>

        <Section title="Testing">
          <Card>
            <Checkbox
              checked={isTest}
              detail="Made-up vouchers that only the agents you choose can sell."
              onChange={(event) => setIsTest(event.target.checked)}
            >
              These vouchers are for testing
            </Checkbox>
            {isTest ? (
              <TestAgents
                agents={agents}
                chosen={testAgentIds}
                onChange={setTestAgentIds}
              />
            ) : null}
          </Card>
        </Section>

        <Section title="Vouchers">
          <Card>
            {problems.length > 0 ? (
              <Alert
                title={`${count(
                  new Set(problems.map((problem) => problem.rowNumber)).size,
                  "voucher needs",
                  "vouchers need"
                )} a correction`}
                variant="destructive"
              >
                Nothing was added. Fix the marked fields and check again.
              </Alert>
            ) : null}
            <ol className="flex flex-col gap-4">
              {entries.map((entry, index) => {
                const mine = problems.filter(
                  (problem) => problem.rowNumber === index + FIRST_ROW
                )
                const serial = mine.find(
                  (problem) => problem.field === "serial_number"
                )
                const pin = mine.find((problem) => problem.field === "pin")
                const number = index + 1
                return (
                  <li className="flex items-start gap-3" key={entry.key}>
                    <span className="flex h-10 w-6 shrink-0 items-center text-muted-foreground tabular-nums">
                      {number}
                    </span>
                    <div className="grid min-w-0 flex-1 gap-2 sm:grid-cols-2">
                      <Field>
                        <Input
                          aria-invalid={serial !== undefined}
                          aria-label={`Serial number of voucher ${number}`}
                          autoComplete="off"
                          className="font-mono"
                          maxLength={64}
                          onChange={(event) =>
                            change(entry.key, {
                              serialNumber: event.target.value,
                            })
                          }
                          placeholder="Serial number"
                          spellCheck={false}
                          value={entry.serialNumber}
                        />
                        <FieldError>{serial && explain(serial)}</FieldError>
                      </Field>
                      <Field>
                        <Input
                          aria-invalid={pin !== undefined}
                          aria-label={`PIN of voucher ${number}`}
                          autoComplete="off"
                          className="font-mono"
                          inputMode="numeric"
                          maxLength={12}
                          onChange={(event) =>
                            change(entry.key, { pin: event.target.value })
                          }
                          placeholder="12-digit PIN"
                          value={entry.pin}
                        />
                        <FieldError>{pin && explain(pin)}</FieldError>
                      </Field>
                    </div>
                    {entries.length > 1 ? (
                      <Button
                        aria-label={`Remove voucher ${number}`}
                        onClick={() => {
                          setProblems([])
                          setEntries((current) =>
                            current.filter((other) => other.key !== entry.key)
                          )
                        }}
                        size="icon"
                        type="button"
                        variant="ghost"
                      >
                        <Icon icon={Cancel01Icon} />
                      </Button>
                    ) : null}
                  </li>
                )
              })}
            </ol>
            <div>
              <Button
                onClick={() => {
                  setProblems([])
                  const key = (nextKey.current += 1)
                  setEntries((current) => [
                    ...current,
                    { key, serialNumber: "", pin: "" },
                  ])
                }}
                type="button"
                variant="outline"
              >
                <Icon icon={PlusSignIcon} />
                Another voucher
              </Button>
            </div>
          </Card>
        </Section>

        <div className="flex flex-col items-start gap-4">
          {failed}
          <Button
            disabled={!complete}
            pending={pending}
            size="lg"
            type="submit"
          >
            Check {count(entries.length, "voucher")}
          </Button>
        </div>
      </form>
    </>
  )
}
