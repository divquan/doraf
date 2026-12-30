"use client"

import * as React from "react"
import { OTPInput, OTPInputContext } from "input-otp"

import { cn } from "@workspace/ui/lib/utils"

/** A six-digit code from an SMS. Fills itself on phones that offer the code. */
function CodeInput({
  length = 6,
  ...props
}: Omit<
  React.ComponentProps<typeof OTPInput>,
  "maxLength" | "children" | "render"
> & { length?: number }) {
  return (
    <OTPInput
      autoComplete="one-time-code"
      containerClassName="flex items-center has-disabled:opacity-50"
      data-slot="code-input"
      inputMode="numeric"
      maxLength={length}
      pattern="[0-9]*"
      pushPasswordManagerStrategy="none"
      spellCheck={false}
      {...props}
    >
      <div className="grid w-full auto-cols-fr grid-flow-col gap-2">
        {Array.from({ length }, (_, index) => (
          <CodeSlot index={index} key={index} />
        ))}
      </div>
    </OTPInput>
  )
}

function CodeSlot({ index }: { index: number }) {
  const context = React.useContext(OTPInputContext)
  const { char, hasFakeCaret, isActive } = context?.slots[index] ?? {}

  return (
    <div
      className={cn(
        "relative flex h-12 min-w-0 items-center justify-center rounded-md border border-input bg-card text-lg font-medium tabular-nums transition-colors",
        isActive && "border-ring ring-1 ring-ring"
      )}
      data-active={isActive}
    >
      {char}
      {hasFakeCaret ? (
        <div className="h-6 w-px animate-caret-blink bg-foreground" />
      ) : null}
    </div>
  )
}

export { CodeInput }
