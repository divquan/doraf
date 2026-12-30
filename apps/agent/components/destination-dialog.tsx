"use client"

import { type FormEvent, useState } from "react"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import {
  Dialog,
  DialogBody,
  DialogClose,
  DialogFooter,
  DialogHeader,
  DialogPopup,
} from "@workspace/ui/components/dialog"
import {
  Field,
  FieldDescription,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Detail, DetailList } from "@workspace/ui/components/list"
import {
  NativeSelect,
  NativeSelectOption,
} from "@workspace/ui/components/native-select"
import { networkName } from "@workspace/ui/lib/format"
import { messageOf, send } from "@workspace/ui/lib/request"

import { type PayoutDestination } from "@/lib/types"

const networks = ["MTN", "TELECEL", "AIRTELTIGO"]

/** Choose the network, see whose account it is, and only then save it. */
export function DestinationDialog({
  phoneMask,
  current,
  open,
  onOpenChange,
  onSaved,
}: {
  phoneMask: string
  current: PayoutDestination | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved: (destination: PayoutDestination) => void
}) {
  const [network, setNetwork] = useState(current?.network ?? "MTN")
  const [owner, setOwner] = useState<string | null>(null)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setPending(true)
    setError(null)
    try {
      if (owner === null) {
        const account = await send<{ accountName: string }>(
          "/api/payouts/destination/validate",
          {
            body: { network },
            fallback: "We could not find this account. Is the network right?",
          }
        )
        setOwner(account.accountName)
      } else {
        const saved = await send<PayoutDestination>(
          "/api/payouts/destination",
          { body: { network }, fallback: "The account could not be saved." }
        )
        setOwner(null)
        onSaved(saved)
      }
    } catch (cause) {
      setError(messageOf(cause))
    } finally {
      setPending(false)
    }
  }

  return (
    <Dialog
      onOpenChange={(nowOpen) => {
        if (!nowOpen) {
          setOwner(null)
          setError(null)
        }
        onOpenChange(nowOpen)
      }}
      open={open}
    >
      <DialogPopup>
        <DialogHeader
          description={
            owner === null
              ? "We pay your earnings here."
              : "Is this your account?"
          }
          title="Mobile Money account"
        />
        <form onSubmit={submit}>
          <DialogBody>
            {error ? <Alert variant="destructive">{error}</Alert> : null}
            {owner === null ? (
              <Field>
                <FieldLabel htmlFor="network">Network</FieldLabel>
                <NativeSelect
                  disabled={pending}
                  id="network"
                  onChange={(event) => setNetwork(event.target.value)}
                  value={network}
                >
                  {networks.map((code) => (
                    <NativeSelectOption key={code} value={code}>
                      {networkName(code)}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
                <FieldDescription>
                  We only pay the number you registered with,{" "}
                  <span className="whitespace-nowrap tabular-nums">
                    {phoneMask}
                  </span>
                  .
                </FieldDescription>
              </Field>
            ) : (
              <DetailList className="my-0">
                <Detail label="Name">{owner}</Detail>
                <Detail label="Network">{networkName(network)}</Detail>
                <Detail label="Number">
                  <span className="tabular-nums">{phoneMask}</span>
                </Detail>
              </DetailList>
            )}
          </DialogBody>
          <DialogFooter>
            {owner === null ? (
              <DialogClose
                render={
                  <Button disabled={pending} type="button" variant="outline" />
                }
              >
                Cancel
              </DialogClose>
            ) : (
              <Button
                disabled={pending}
                onClick={() => setOwner(null)}
                type="button"
                variant="outline"
              >
                Back
              </Button>
            )}
            <Button pending={pending} type="submit">
              {owner === null ? "Find account" : "Yes, pay me here"}
            </Button>
          </DialogFooter>
        </form>
      </DialogPopup>
    </Dialog>
  )
}
