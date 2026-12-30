import * as React from "react"
import { Input as InputPrimitive } from "@base-ui/react/input"

import { cn } from "@workspace/ui/lib/utils"

/** The look of every control a person types into or picks from. */
const controlClass =
  "h-10 w-full min-w-0 rounded-md border border-input bg-card px-3 text-base transition-colors outline-none placeholder:text-muted-foreground/70 hover:border-muted-foreground focus-visible:border-ring focus-visible:ring-1 focus-visible:ring-ring disabled:pointer-events-none disabled:bg-muted disabled:text-muted-foreground aria-invalid:border-destructive aria-invalid:ring-destructive sm:text-sm"

function Input({ className, ...props }: React.ComponentProps<"input">) {
  return (
    <InputPrimitive
      className={cn(controlClass, className)}
      data-slot="input"
      {...props}
    />
  )
}

/** An amount in cedis: the unit is part of the field, not of the label. */
function MoneyInput({ className, ...props }: React.ComponentProps<"input">) {
  return (
    <div className={cn("relative w-full", className)}>
      <span
        aria-hidden="true"
        className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-base text-muted-foreground sm:text-sm"
      >
        GH₵
      </span>
      <Input
        className="pl-12 tabular-nums"
        inputMode="decimal"
        placeholder="0.00"
        {...props}
      />
    </div>
  )
}

function Textarea({ className, ...props }: React.ComponentProps<"textarea">) {
  return (
    <textarea
      className={cn(controlClass, "h-auto min-h-20 py-2", className)}
      data-slot="textarea"
      {...props}
    />
  )
}

export { controlClass, Input, MoneyInput, Textarea }
