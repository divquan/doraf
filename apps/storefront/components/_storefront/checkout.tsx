"use client"

import { type FormEvent, useState } from "react"

import { Alert } from "@workspace/ui/components/alert"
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
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input } from "@workspace/ui/components/input"
import { Detail, DetailList } from "@workspace/ui/components/list"
import { Spinner } from "@workspace/ui/components/spinner"
import { Steps } from "@workspace/ui/components/steps"
import { Segmented } from "@workspace/ui/components/toggle-group"
import { count, money } from "@workspace/ui/lib/format"

import { type StorefrontProduct } from "./types"
import {
  type DeliveryDetails,
  normalizePhone,
  useCheckout,
} from "./use-checkout"
import { VoucherSlip } from "./voucher-slip"

const steps = ["Details", "Pay", "Codes"] as const
const quantities = ["1", "2", "3", "4", "5"].map((value) => ({
  value,
  label: value,
}))
const noDetails: DeliveryDetails = {
  phone: "",
  phoneAgain: "",
  email: "",
  emailAgain: "",
}

export function Checkout({
  open,
  onOpenChange,
  product,
  webSalesId,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  product: StorefrontProduct
  webSalesId: string
}) {
  const [reviewing, setReviewing] = useState(false)
  const [quantity, setQuantity] = useState(1)
  const [details, setDetails] = useState(noDetails)
  const checkout = useCheckout({
    webSalesId,
    product,
    quantity,
    details,
    open,
  })
  const { order, phase } = checkout
  const total = order?.totalMinor ?? product.retailPriceMinor * quantity

  function startOver() {
    checkout.startOver()
    setReviewing(false)
  }

  const paid = Boolean(order) && phase === "paid"
  const step = paid ? 2 : reviewing ? 1 : 0

  return (
    <Dialog onOpenChange={onOpenChange} open={open}>
      <DialogPopup>
        <DialogHeader
          description={
            step === 0
              ? product.scopeDisclosure
              : step === 1
                ? order
                  ? undefined
                  : "Check the number. Your codes go there."
                : undefined
          }
          title={
            step === 0
              ? product.name
              : step === 1
                ? order
                  ? "Finish paying"
                  : "Review your order"
                : "Paid"
          }
        />
        <div className="px-6 pt-4">
          <Steps
            current={paid && checkout.reveal ? steps.length : step}
            steps={steps}
          />
        </div>

        {step === 0 ? (
          <DetailsForm
            details={details}
            onDetails={setDetails}
            onQuantity={setQuantity}
            onSubmit={() => setReviewing(true)}
            quantity={quantity}
            total={money(total)}
          />
        ) : null}

        {step === 1 ? (
          <>
            <DialogBody>
              {checkout.error ? (
                <Alert variant="destructive">{checkout.error}</Alert>
              ) : null}
              {order ? <PaymentState phase={phase} /> : null}
              <DetailList>
                <Detail label="Checker">{product.name}</Detail>
                <Detail label="Quantity">
                  {quantity > 1
                    ? `${quantity} × ${money(product.retailPriceMinor)}`
                    : quantity}
                </Detail>
                <Detail label="Codes sent to">
                  {order?.deliveryPhoneMask ?? spacedPhone(details.phone)}
                </Detail>
                {details.email.trim() ? (
                  <Detail label="And by email to">
                    <span className="break-all">
                      {order?.deliveryEmailMask ?? details.email.trim()}
                    </span>
                  </Detail>
                ) : null}
                <Detail label="Total">
                  <span className="text-lg font-semibold">{money(total)}</span>
                </Detail>
                {order ? (
                  <Detail label="Order">
                    <Reference value={order.orderReference} />
                  </Detail>
                ) : null}
              </DetailList>
              {order ? null : (
                <p className="text-pretty text-muted-foreground">
                  Each checker checks one candidate, for one examination year,
                  up to three times. Paystack takes the payment; we never see
                  your Mobile Money PIN.
                </p>
              )}
            </DialogBody>
            <DialogFooter>
              {order ? (
                <PaymentActions checkout={checkout} onStartOver={startOver} />
              ) : (
                <>
                  <Button
                    disabled={checkout.pending}
                    onClick={() => {
                      checkout.clearError()
                      setReviewing(false)
                    }}
                    size="lg"
                    type="button"
                    variant="outline"
                  >
                    Back
                  </Button>
                  <Button
                    className="sm:flex-1"
                    onClick={checkout.reserve}
                    pending={checkout.pending}
                    size="lg"
                    type="button"
                  >
                    Pay {money(total)}
                  </Button>
                </>
              )}
            </DialogFooter>
          </>
        ) : null}

        {step === 2 && order ? (
          <>
            <DialogBody>
              {checkout.error ? (
                <Alert
                  action={
                    <Button
                      onClick={checkout.loadCodesAgain}
                      type="button"
                      variant="outline"
                    >
                      Load the codes
                    </Button>
                  }
                  variant="warning"
                >
                  {checkout.error}
                </Alert>
              ) : null}
              {checkout.reveal ? (
                <>
                  <p className="text-pretty text-muted-foreground">
                    Here {quantity === 1 ? "is your code" : "are your codes"}.
                    We also sent {quantity === 1 ? "it" : "them"} to{" "}
                    <span className="font-medium whitespace-nowrap text-foreground tabular-nums">
                      {order.deliveryPhoneMask}
                    </span>
                    .
                  </p>
                  {checkout.reveal.vouchers.map((voucher) => (
                    <VoucherSlip
                      key={voucher.position}
                      pin={voucher.pin}
                      position={voucher.position}
                      product={checkout.reveal!.product.name}
                      serialNumber={voucher.serialNumber}
                      total={checkout.reveal!.vouchers.length}
                    />
                  ))}
                  <p className="text-pretty text-muted-foreground">
                    {checkout.reveal.usageReminder}
                  </p>
                </>
              ) : checkout.needsAttention ? (
                <Alert title="We have your payment" variant="warning">
                  Your codes are taking longer than usual and our team is on it.
                  They will arrive by SMS. Keep the order reference below.
                </Alert>
              ) : checkout.error ? null : (
                <Working>Getting your codes…</Working>
              )}
              <DetailList>
                <Detail label="Order">
                  <Reference value={order.orderReference} />
                </Detail>
              </DetailList>
              <p className="text-pretty text-muted-foreground">
                Keep this reference. With it you can see your codes again at{" "}
                <a className="underline underline-offset-4" href="/recover">
                  See my codes
                </a>
                .
              </p>
            </DialogBody>
            <DialogFooter>
              <Button
                onClick={startOver}
                size="lg"
                type="button"
                variant="outline"
              >
                Buy another
              </Button>
              <Button
                className="sm:flex-1"
                onClick={() => onOpenChange(false)}
                size="lg"
                type="button"
              >
                Done
              </Button>
            </DialogFooter>
          </>
        ) : null}
      </DialogPopup>
    </Dialog>
  )
}

function DetailsForm({
  details,
  onDetails,
  quantity,
  onQuantity,
  total,
  onSubmit,
}: {
  details: DeliveryDetails
  onDetails: (details: DeliveryDetails) => void
  quantity: number
  onQuantity: (quantity: number) => void
  total: string
  onSubmit: () => void
}) {
  const [checked, setChecked] = useState(false)
  const set = (field: keyof DeliveryDetails) => (value: string) =>
    onDetails({ ...details, [field]: value })

  const phoneDiffers =
    normalizePhone(details.phone) !== normalizePhone(details.phoneAgain)
  const emailDiffers =
    details.email.trim() !== "" &&
    details.email.trim().toLowerCase() !==
      details.emailAgain.trim().toLowerCase()

  function submit(event: FormEvent) {
    event.preventDefault()
    setChecked(true)
    if (phoneDiffers || emailDiffers) return
    onSubmit()
  }

  return (
    <form className="contents" onSubmit={submit}>
      <DialogBody>
        <FieldGroup>
          <Field>
            <span className="font-medium">How many?</span>
            <Segmented
              label="How many checkers"
              onChange={(value) => onQuantity(Number(value))}
              options={quantities}
              value={String(quantity)}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="checkout-phone">
              Phone number for the codes
            </FieldLabel>
            <Input
              autoComplete="tel"
              id="checkout-phone"
              inputMode="tel"
              onChange={(event) => set("phone")(event.target.value)}
              placeholder="024 123 4567"
              required
              type="tel"
              value={details.phone}
            />
            <FieldDescription>
              It can differ from the number that pays.
            </FieldDescription>
          </Field>
          <Field>
            <FieldLabel htmlFor="checkout-phone-again">
              Type the number again
            </FieldLabel>
            <Input
              aria-describedby="checkout-phone-error"
              aria-invalid={checked && phoneDiffers}
              autoComplete="off"
              id="checkout-phone-again"
              inputMode="tel"
              onChange={(event) => set("phoneAgain")(event.target.value)}
              required
              type="tel"
              value={details.phoneAgain}
            />
            <FieldError id="checkout-phone-error">
              {checked && phoneDiffers
                ? "The two numbers are not the same."
                : null}
            </FieldError>
          </Field>
          <Field>
            <FieldLabel htmlFor="checkout-email" optional>
              Email
            </FieldLabel>
            <Input
              autoComplete="email"
              id="checkout-email"
              onChange={(event) => set("email")(event.target.value)}
              placeholder="you@example.com"
              type="email"
              value={details.email}
            />
          </Field>
          {details.email.trim() ? (
            <Field>
              <FieldLabel htmlFor="checkout-email-again">
                Type the email again
              </FieldLabel>
              <Input
                aria-describedby="checkout-email-error"
                aria-invalid={checked && emailDiffers}
                autoComplete="off"
                id="checkout-email-again"
                onChange={(event) => set("emailAgain")(event.target.value)}
                required
                type="email"
                value={details.emailAgain}
              />
              <FieldError id="checkout-email-error">
                {checked && emailDiffers
                  ? "The two addresses are not the same."
                  : null}
              </FieldError>
            </Field>
          ) : null}
        </FieldGroup>
      </DialogBody>
      <DialogFooter className="flex-row items-center justify-between sm:justify-between">
        <p>
          <span className="block text-xs text-muted-foreground">
            {count(quantity, "checker")}
          </span>
          <span className="text-lg font-semibold tabular-nums">{total}</span>
        </p>
        <Button size="lg" type="submit">
          Continue
        </Button>
      </DialogFooter>
    </form>
  )
}

type CheckoutState = ReturnType<typeof useCheckout>

function PaymentState({ phase }: { phase: CheckoutState["phase"] }) {
  if (phase === "failed") {
    return (
      <Alert title="The payment did not go through" variant="destructive">
        No money was taken for this attempt. Your order and price are still
        held, so you can try again.
      </Alert>
    )
  }
  if (phase === "checking") {
    return (
      <Alert title="Checking with Paystack" variant="warning">
        There is no final answer yet. Do not pay again; this page updates by
        itself.
      </Alert>
    )
  }
  return (
    <Working>
      Waiting for your payment. Approve it in the Paystack window or on your
      phone.
    </Working>
  )
}

function PaymentActions({
  checkout,
  onStartOver,
}: {
  checkout: CheckoutState
  onStartOver: () => void
}) {
  const { phase, pending } = checkout
  if (phase === "checking") {
    return (
      <Button
        className="sm:flex-1"
        onClick={checkout.checkNow}
        pending={pending}
        size="lg"
        type="button"
        variant="outline"
      >
        Check now
      </Button>
    )
  }
  if (phase === "failed") {
    return (
      <>
        <Button
          disabled={pending}
          onClick={onStartOver}
          size="lg"
          type="button"
          variant="outline"
        >
          Change the order
        </Button>
        <Button
          className="sm:flex-1"
          onClick={checkout.retry}
          pending={pending}
          size="lg"
          type="button"
        >
          Try again
        </Button>
      </>
    )
  }
  return (
    <>
      <Button
        className="sm:flex-1"
        onClick={checkout.reopenWindow}
        size="lg"
        type="button"
        variant="outline"
      >
        Open Paystack again
      </Button>
      <Button
        className="sm:flex-1"
        onClick={checkout.checkNow}
        pending={pending}
        size="lg"
        type="button"
      >
        I have paid
      </Button>
    </>
  )
}

/** "0241234567" as "024 123 4567": easier to check before paying. */
function spacedPhone(value: string): string {
  const digits = value.replace(/[^0-9]/g, "")
  return /^0\d{9}$/.test(digits)
    ? `${digits.slice(0, 3)} ${digits.slice(3, 6)} ${digits.slice(6)}`
    : value.trim()
}

function Working({ children }: { children: React.ReactNode }) {
  return (
    <div
      className="flex items-center gap-3 rounded-md bg-muted p-4"
      role="status"
    >
      <Spinner className="text-mark" size="md" />
      <p className="text-pretty">{children}</p>
    </div>
  )
}

function Reference({ value }: { value: string }) {
  return (
    <span className="flex items-center justify-end gap-1">
      <span className="font-mono text-xs break-all">{value}</span>
      <CopyButton label="order reference" value={value} />
    </span>
  )
}
