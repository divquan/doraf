"use client"

import { useEffect, useRef, useState } from "react"
import { WhatsappIcon } from "@hugeicons/core-free-icons"

import { Alert } from "@workspace/ui/components/alert"
import { Badge } from "@workspace/ui/components/badge"
import { Button } from "@workspace/ui/components/button"
import { CopyButton } from "@workspace/ui/components/copy-button"
import {
  Dialog,
  DialogBody,
  DialogFooter,
  DialogHeader,
  DialogPopup,
} from "@workspace/ui/components/dialog"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Icon } from "@workspace/ui/components/icon"
import { Input } from "@workspace/ui/components/input"
import { List, ListRow } from "@workspace/ui/components/list"
import { Steps } from "@workspace/ui/components/steps"
import { cedisText } from "@workspace/ui/lib/format"
import { messageOf, send } from "@workspace/ui/lib/request"

import { PriceField, validPrice } from "@/components/price-field"
import { whatsappShare } from "@/components/store-link"
import { storeSuffix, storeUrl } from "@/lib/storefront-url"
import { type Onboarding } from "@/lib/types"

type Action =
  | "START"
  | "STOREFRONT_CONFIGURED"
  | "PRICES_CONFIGURED"
  | "PRODUCTS_REVIEWED"
  | "STOREFRONT_SHARED"
  | "COMPLETE"
  | "DISMISS"

const stepNames = ["Store", "Prices", "Checkers", "Share"]
const titles = [
  "Name your store",
  "Set your prices",
  "See what you can sell",
  "Share your store",
]
const descriptions = [
  "Buyers see the name. The link is how they find you.",
  "You keep everything above our price.",
  "We hold the stock. This is what is for sale right now.",
  "Your store is open. Send the link to your first buyer.",
]

const validSlug = (slug: string) =>
  slug.length >= 3 && /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(slug)

/** The four steps between registering and the first sale (ADR-0015). */
export function OnboardingDialog({
  initial,
  open,
  onOpenChange,
  onFinished,
}: {
  initial: Onboarding
  open: boolean
  onOpenChange: (open: boolean) => void
  onFinished: () => void
}) {
  const [state, setState] = useState(initial)
  const [step, setStep] = useState(() => {
    const next = initial.steps.findIndex((item) => !item.complete)
    return next === -1 ? initial.steps.length - 1 : next
  })
  const [storeName, setStoreName] = useState(initial.storefront.storeName ?? "")
  const [slug, setSlug] = useState(initial.storefront.slug ?? "")
  const [prices, setPrices] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      initial.prices.map((row) => [
        row.product.id,
        cedisText(row.pricing.retailPriceMinor),
      ])
    )
  )
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const started = useRef(false)

  const record = async (action: Action) => {
    const next = await send<Onboarding>("/api/agent-auth/onboarding", {
      body: { action },
    })
    setState(next)
    return next
  }

  useEffect(() => {
    if (!open || started.current) return
    started.current = true
    // Only counts how many agents begin. It must not stop one who does.
    void send("/api/agent-auth/onboarding", {
      body: { action: "START" },
    }).catch(() => null)
  }, [open])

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

  const url = storeUrl(
    slug.trim() || state.storefront.webSalesId,
    state.storefront.url
  )
  const shared =
    state.steps.find((item) => item.id === "share")?.complete ?? false
  const pricesReady =
    state.prices.length > 0 &&
    state.prices.every(
      (row) => validPrice(row, prices[row.product.id] ?? "") !== null
    )

  const next = [
    {
      ready: storeName.trim() !== "" && validSlug(slug),
      run: async () => {
        await send("/api/agent-auth/storefront", {
          method: "PATCH",
          body: { storeName: storeName.trim(), slug },
        })
        await record("STOREFRONT_CONFIGURED")
      },
    },
    {
      ready: pricesReady,
      run: async () => {
        for (const row of state.prices) {
          const price = validPrice(row, prices[row.product.id] ?? "")
          if (price === null || price === row.pricing.retailPriceMinor) continue
          await send(`/api/agent-auth/prices/${row.product.id}`, {
            body: { retailPriceMinor: price },
          })
        }
        await record("PRICES_CONFIGURED")
      },
    },
    {
      ready: true,
      run: async () => void (await record("PRODUCTS_REVIEWED")),
    },
  ][step]

  function markShared() {
    if (!shared) void run(async () => void (await record("STOREFRONT_SHARED")))
  }

  return (
    <Dialog
      onOpenChange={(nowOpen) => {
        onOpenChange(nowOpen)
        if (!nowOpen)
          void send("/api/agent-auth/onboarding", {
            body: { action: "DISMISS" },
          }).catch(() => null)
      }}
      open={open}
    >
      <DialogPopup size="lg">
        <DialogHeader description={descriptions[step]} title={titles[step]} />
        <form
          onSubmit={(event) => {
            event.preventDefault()
            if (!next?.ready) return
            void run(async () => {
              await next.run()
              setStep(step + 1)
            })
          }}
        >
          <DialogBody>
            <Steps current={step} steps={stepNames} />
            {error ? <Alert variant="destructive">{error}</Alert> : null}

            {step === 0 ? (
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="setup-name">Store name</FieldLabel>
                  <Input
                    id="setup-name"
                    maxLength={60}
                    onChange={(event) => setStoreName(event.target.value)}
                    placeholder="Ama Checkers"
                    value={storeName}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="setup-link">Store link</FieldLabel>
                  <Input
                    aria-describedby="setup-link-help"
                    autoCapitalize="none"
                    autoComplete="off"
                    id="setup-link"
                    maxLength={30}
                    onChange={(event) =>
                      setSlug(
                        event.target.value
                          .toLowerCase()
                          .replace(/\s+/g, "-")
                          .replace(/[^a-z0-9-]/g, "")
                      )
                    }
                    placeholder="ama-checkers"
                    spellCheck={false}
                    value={slug}
                  />
                  <FieldDescription id="setup-link-help">
                    {slug ? (
                      <span className="font-medium break-words text-foreground">
                        {slug}
                        {storeSuffix(state.storefront.url)}
                      </span>
                    ) : (
                      "At least three letters or numbers."
                    )}{" "}
                    Choose it once: this is the address your buyers keep.
                  </FieldDescription>
                </Field>
              </FieldGroup>
            ) : null}

            {step === 1 ? (
              state.prices.length === 0 ? (
                <Alert title="No prices to set yet">
                  We have not released any checkers. Come back later.
                </Alert>
              ) : (
                <FieldGroup>
                  {state.prices.map((row) => (
                    <PriceField
                      key={row.product.id}
                      label={row.product.name}
                      onChange={(value) =>
                        setPrices((all) => ({
                          ...all,
                          [row.product.id]: value,
                        }))
                      }
                      row={row}
                      value={prices[row.product.id] ?? ""}
                    />
                  ))}
                </FieldGroup>
              )
            ) : null}

            {step === 2 ? (
              <List className="-mx-6 border-y">
                {state.prices.map((row) => (
                  <ListRow
                    aside={
                      row.product.status === "ACTIVE" ? (
                        <Badge variant="success">In stock</Badge>
                      ) : (
                        <Badge variant="warning">Unavailable</Badge>
                      )
                    }
                    detail={row.product.scopeDisclosure}
                    key={row.product.id}
                    title={row.product.name}
                  />
                ))}
              </List>
            ) : null}

            {step === 3 ? (
              <div className="flex flex-col gap-4">
                <a
                  className="w-fit max-w-full text-link text-lg font-medium break-words focus-ring"
                  href={url}
                  onClick={markShared}
                  rel="noopener noreferrer"
                  target="_blank"
                >
                  {url.replace(/^https?:\/\//, "")}
                </a>
                <div
                  className="flex flex-wrap gap-2"
                  onClickCapture={markShared}
                >
                  <CopyButton label="store link" value={url}>
                    Copy link
                  </CopyButton>
                  <Button
                    render={
                      <a
                        href={whatsappShare(url)}
                        rel="noopener noreferrer"
                        target="_blank"
                      />
                    }
                    variant="outline"
                  >
                    <Icon icon={WhatsappIcon} />
                    Share on WhatsApp
                  </Button>
                </div>
              </div>
            ) : null}
          </DialogBody>
          <DialogFooter>
            {step > 0 ? (
              <Button
                disabled={pending}
                onClick={() => {
                  setError(null)
                  setStep(step - 1)
                }}
                type="button"
                variant="outline"
              >
                Back
              </Button>
            ) : null}
            {step < 3 ? (
              <Button disabled={!next?.ready} pending={pending} type="submit">
                Continue
              </Button>
            ) : (
              <Button
                disabled={!shared}
                onClick={() =>
                  run(async () => {
                    await record("COMPLETE")
                    onFinished()
                  })
                }
                pending={pending}
                type="button"
              >
                {shared ? "Done" : "Copy or share it first"}
              </Button>
            )}
          </DialogFooter>
        </form>
      </DialogPopup>
    </Dialog>
  )
}
