"use client"

import { type FormEvent, useState } from "react"

import { Alert } from "@workspace/ui/components/alert"
import { Tick } from "@workspace/ui/components/brand"
import { Button } from "@workspace/ui/components/button"
import { Card } from "@workspace/ui/components/card"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input } from "@workspace/ui/components/input"
import { money } from "@workspace/ui/lib/format"
import { messageOf, send } from "@workspace/ui/lib/request"
import { useLeaveWarning } from "@workspace/ui/lib/use-leave-warning"

import { type PricingRow, type StoreSettings } from "@/lib/types"

const fields = [
  {
    name: "storeName",
    label: "Store name",
    maxLength: 60,
  },
  {
    name: "tagline",
    label: "One line about your store",
    maxLength: 120,
    placeholder: "WAEC checkers by SMS, any time of day",
  },
  {
    name: "whatsappNumber",
    label: "WhatsApp number",
    maxLength: 20,
    placeholder: "024 123 4567",
    help: "Adds a button to your store for questions from buyers.",
    inputMode: "tel",
  },
  {
    name: "announcement",
    label: "Notice at the top",
    maxLength: 200,
    placeholder: "WASSCE results are out",
  },
  {
    name: "logoUrl",
    label: "Logo",
    maxLength: 255,
    placeholder: "https://",
    help: "The web address of a square picture.",
    inputMode: "url",
  },
  {
    name: "bannerUrl",
    label: "Banner",
    maxLength: 255,
    placeholder: "https://",
    help: "The web address of a picture three times as wide as it is high.",
    inputMode: "url",
  },
] as const

type Name = (typeof fields)[number]["name"]
type Values = Record<Name, string>

function valuesOf(settings: StoreSettings): Values {
  return Object.fromEntries(
    fields.map(({ name }) => [name, settings[name] ?? ""])
  ) as Values
}

/** How the store looks, with the result beside it while the agent types. */
export function StoreForm({
  settings,
  agentName,
  rows,
  readOnly,
}: {
  settings: StoreSettings
  agentName: string
  rows: PricingRow[]
  readOnly: boolean
}) {
  const [saved, setSaved] = useState(() => valuesOf(settings))
  const [values, setValues] = useState(saved)
  const [state, setState] = useState<"idle" | "saving" | "saved">("idle")
  const [error, setError] = useState<string | null>(null)
  const changed = fields.filter(
    ({ name }) => values[name].trim() !== saved[name]
  )
  const unsaved = changed.length > 0
  useLeaveWarning(unsaved)

  async function save(event: FormEvent) {
    event.preventDefault()
    if (!unsaved) return
    setState("saving")
    setError(null)
    try {
      // Only what changed. An empty value clears the field.
      const updated = await send<StoreSettings>("/api/agent-auth/storefront", {
        method: "PATCH",
        body: Object.fromEntries(
          changed.map(({ name }) => [name, values[name].trim()])
        ),
        fallback: "Your store could not be saved.",
      })
      const next = valuesOf(updated)
      setSaved(next)
      setValues(next)
      setState("saved")
    } catch (cause) {
      setError(messageOf(cause))
      setState("idle")
    }
  }

  return (
    <div className="grid items-start gap-4 lg:grid-cols-5">
      <Card className="lg:col-span-3">
        <form className="flex flex-col gap-6" onSubmit={save}>
          <FieldGroup>
            {fields.map((field) => (
              <Field key={field.name}>
                <FieldLabel
                  htmlFor={field.name}
                  optional={field.name !== "storeName"}
                >
                  {field.label}
                </FieldLabel>
                <Input
                  aria-describedby={
                    "help" in field ? `${field.name}-help` : undefined
                  }
                  disabled={readOnly || state === "saving"}
                  id={field.name}
                  inputMode={"inputMode" in field ? field.inputMode : undefined}
                  maxLength={field.maxLength}
                  onChange={(event) => {
                    setState("idle")
                    setValues({ ...values, [field.name]: event.target.value })
                  }}
                  placeholder={
                    "placeholder" in field ? field.placeholder : agentName
                  }
                  value={values[field.name]}
                />
                {"help" in field ? (
                  <FieldDescription id={`${field.name}-help`}>
                    {field.help}
                  </FieldDescription>
                ) : null}
              </Field>
            ))}
          </FieldGroup>
          {error ? <Alert variant="destructive">{error}</Alert> : null}
          {readOnly ? null : (
            <div className="flex flex-wrap items-center gap-3">
              <Button
                disabled={!unsaved}
                pending={state === "saving"}
                type="submit"
              >
                Save changes
              </Button>
              {unsaved && state !== "saving" ? (
                <Button
                  onClick={() => {
                    setValues(saved)
                    setError(null)
                  }}
                  type="button"
                  variant="ghost"
                >
                  Undo
                </Button>
              ) : null}
              <p className="flex items-center gap-2 font-medium" role="status">
                {state === "saved" && !unsaved ? (
                  <>
                    <Tick draw />
                    Saved. Buyers see it now.
                  </>
                ) : null}
              </p>
            </div>
          )}
        </form>
      </Card>
      <Preview agentName={agentName} rows={rows} values={values} />
    </div>
  )
}

/** The top of the store as buyers get it on a phone. */
function Preview({
  values,
  agentName,
  rows,
}: {
  values: Values
  agentName: string
  rows: PricingRow[]
}) {
  const name = values.storeName.trim() || agentName
  const picture = (url: string) => /^https:\/\/\S+\.\S+/.test(url.trim())
  const forSale = rows.filter(
    (row) =>
      row.pricing.retailPriceMinor !== null && row.product.status === "ACTIVE"
  )

  return (
    <figure className="flex flex-col gap-2 lg:sticky lg:top-8 lg:col-span-2">
      <Card aria-hidden="true" className="bg-background" flush>
        {values.announcement.trim() ? (
          <p className="border-b bg-mark-subtle px-4 py-2 text-center text-xs text-pretty">
            {values.announcement}
          </p>
        ) : null}
        <div className="flex flex-col gap-4 p-4">
          {picture(values.bannerUrl) ? (
            /* eslint-disable-next-line @next/next/no-img-element -- any address the agent types */
            <img
              alt=""
              className="aspect-banner w-full rounded-md bg-muted object-cover"
              src={values.bannerUrl.trim()}
            />
          ) : null}
          <div className="flex items-center gap-3">
            {picture(values.logoUrl) ? (
              /* eslint-disable-next-line @next/next/no-img-element -- any address the agent types */
              <img
                alt=""
                className="size-12 shrink-0 rounded-md border bg-card object-cover"
                src={values.logoUrl.trim()}
              />
            ) : (
              <span className="flex size-12 shrink-0 items-center justify-center rounded-md bg-primary text-lg font-semibold text-primary-foreground">
                {name.charAt(0).toUpperCase()}
              </span>
            )}
            <div className="flex min-w-0 flex-col">
              <p className="truncate text-base font-semibold">{name}</p>
              {values.tagline.trim() ? (
                <p className="text-xs text-pretty text-muted-foreground">
                  {values.tagline}
                </p>
              ) : null}
            </div>
          </div>
          <ul className="flex flex-col divide-y rounded-md border bg-card">
            {forSale.map((row) => (
              <li
                className="flex items-center justify-between gap-4 px-3 py-2 text-xs"
                key={row.product.id}
              >
                <span>{row.product.name}</span>
                <span className="font-medium tabular-nums">
                  {money(row.pricing.retailPriceMinor ?? 0)}
                </span>
              </li>
            ))}
          </ul>
        </div>
      </Card>
      <figcaption className="text-xs text-muted-foreground">
        What buyers see
      </figcaption>
    </figure>
  )
}
