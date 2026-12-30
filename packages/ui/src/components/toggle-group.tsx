"use client"

import * as React from "react"
import { Toggle } from "@base-ui/react/toggle"
import { ToggleGroup as ToggleGroupPrimitive } from "@base-ui/react/toggle-group"

import { cn } from "@workspace/ui/lib/utils"

/** One choice out of a few, all visible. */
function Segmented<T extends string>({
  value,
  onChange,
  options,
  label,
  className,
}: {
  value: T
  onChange: (value: T) => void
  options: ReadonlyArray<{ value: T; label: React.ReactNode }>
  label: string
  className?: string
}) {
  return (
    <ToggleGroupPrimitive
      aria-label={label}
      className={cn(
        "grid w-full auto-cols-fr grid-flow-col gap-1 rounded-md bg-muted p-1",
        className
      )}
      onValueChange={(next) => {
        const chosen = next[0] as T | undefined
        if (chosen) onChange(chosen)
      }}
      value={[value]}
    >
      {options.map((option) => (
        <Toggle
          className="h-8 rounded-sm px-3 text-sm font-medium text-muted-foreground focus-ring transition-colors hover:text-foreground data-pressed:bg-card data-pressed:text-foreground data-pressed:ring-1 data-pressed:ring-border"
          key={option.value}
          value={option.value}
        >
          {option.label}
        </Toggle>
      ))}
    </ToggleGroupPrimitive>
  )
}

export { Segmented }
