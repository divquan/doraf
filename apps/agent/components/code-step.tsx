"use client"

import { useEffect, useRef, useState } from "react"

import { Button } from "@workspace/ui/components/button"
import {
  Field,
  FieldDescription,
  FieldLabel,
} from "@workspace/ui/components/field"
import { CodeInput } from "@workspace/ui/components/input-otp"

/** Seconds to give an SMS before offering help and another one. */
const PATIENCE = 30

/**
 * The field for a code from an SMS. When the code takes long it says what to
 * check, and offers another one.
 */
export function CodeStep({
  id,
  sentTo,
  value,
  onChange,
  onComplete,
  onResend,
  disabled,
}: {
  id: string
  /** The phone number, whole or masked. */
  sentTo: string
  value: string
  onChange: (value: string) => void
  onComplete?: () => void
  /** Sends a new code. Reports its own failure. */
  onResend: () => Promise<boolean>
  disabled?: boolean
}) {
  const [resend, setResend] = useState<"idle" | "sending" | "sent">("idle")
  const [wait, setWait] = useState(PATIENCE)
  const input = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (wait === 0) return
    const timer = setTimeout(() => setWait(wait - 1), 1000)
    return () => clearTimeout(timer)
  }, [wait])

  // At first, and again after a code that was wrong or was replaced.
  useEffect(() => {
    if (!disabled) input.current?.focus()
  }, [disabled])

  async function sendAnother() {
    setResend("sending")
    const sent = await onResend()
    setResend(sent ? "sent" : "idle")
    if (sent) setWait(PATIENCE)
  }

  return (
    <Field>
      <FieldLabel htmlFor={id}>Six-digit code</FieldLabel>
      <CodeInput
        disabled={disabled}
        id={id}
        onChange={onChange}
        onComplete={onComplete}
        ref={input}
        value={value}
      />
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
        <FieldDescription>
          Sent to{" "}
          <span className="whitespace-nowrap tabular-nums">{sentTo}</span>.
          Works for 5 minutes.
        </FieldDescription>
        <Button
          disabled={disabled || resend === "sending" || wait > 0}
          onClick={sendAnother}
          type="button"
          variant="link"
        >
          {resend === "sending"
            ? "Sending…"
            : wait > 0
              ? `New code in ${wait} s`
              : "Send a new code"}
        </Button>
      </div>
      <p className="text-success empty:hidden" role="status">
        {resend === "sent" && wait > 0
          ? "New code sent. The old one no longer works."
          : ""}
      </p>
      <p
        className="text-pretty text-muted-foreground empty:hidden"
        role="status"
      >
        {wait === 0
          ? "No code yet? Check that this is the right number, and that the phone is on and has signal. Then send a new code."
          : ""}
      </p>
    </Field>
  )
}
