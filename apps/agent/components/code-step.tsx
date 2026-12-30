"use client"

import { useState } from "react"

import { Button } from "@workspace/ui/components/button"
import {
  Field,
  FieldDescription,
  FieldLabel,
} from "@workspace/ui/components/field"
import { CodeInput } from "@workspace/ui/components/input-otp"

/** The field for a code from an SMS, and a way to ask for another one. */
export function CodeStep({
  id,
  phoneMask,
  value,
  onChange,
  onComplete,
  onResend,
  disabled,
}: {
  id: string
  phoneMask: string
  value: string
  onChange: (value: string) => void
  onComplete?: () => void
  /** Sends a new code. Reports its own failure. */
  onResend: () => Promise<boolean>
  disabled?: boolean
}) {
  const [resend, setResend] = useState<"idle" | "sending" | "sent">("idle")

  async function sendAnother() {
    setResend("sending")
    const sent = await onResend()
    setResend(sent ? "sent" : "idle")
  }

  return (
    <Field>
      <FieldLabel htmlFor={id}>Six-digit code</FieldLabel>
      <CodeInput
        autoFocus
        disabled={disabled}
        id={id}
        onChange={onChange}
        onComplete={onComplete}
        value={value}
      />
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
        <FieldDescription>
          Sent to{" "}
          <span className="whitespace-nowrap tabular-nums">{phoneMask}</span>.
          Works for 5 minutes.
        </FieldDescription>
        <Button
          disabled={disabled || resend === "sending"}
          onClick={sendAnother}
          type="button"
          variant="link"
        >
          {resend === "sending" ? "Sending…" : "Send a new code"}
        </Button>
      </div>
      <p className="text-success empty:hidden" role="status">
        {resend === "sent" ? "New code sent. The old one no longer works." : ""}
      </p>
    </Field>
  )
}
