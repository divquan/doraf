"use client"

import * as React from "react"
import { Copy01Icon } from "@hugeicons/core-free-icons"

import { Tick } from "@workspace/ui/components/brand"
import { Button } from "@workspace/ui/components/button"
import { Icon } from "@workspace/ui/components/icon"

/** Copies a value and answers with the tick. */
function CopyButton({
  value,
  label,
  children,
  ...props
}: {
  value: string
  /** What is copied, for people who do not see the icon: "serial number". */
  label: string
} & Omit<React.ComponentProps<typeof Button>, "value" | "onClick">) {
  const [state, setState] = React.useState<"idle" | "copied" | "failed">("idle")
  const timer = React.useRef<number | null>(null)

  React.useEffect(
    () => () => {
      if (timer.current) window.clearTimeout(timer.current)
    },
    []
  )

  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setState("copied")
    } catch {
      setState("failed")
    }
    if (timer.current) window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => setState("idle"), 2_000)
  }

  return (
    <Button
      aria-label={children ? undefined : `Copy ${label}`}
      onClick={copy}
      size={children ? "default" : "icon-sm"}
      type="button"
      variant={children ? "outline" : "ghost"}
      {...props}
    >
      {state === "copied" ? <Tick draw /> : <Icon icon={Copy01Icon} />}
      {children && state === "copied" ? "Copied" : children}
      <span className="sr-only" role="status">
        {state === "copied"
          ? `${label} copied`
          : state === "failed"
            ? `Could not copy the ${label}. Select it and copy it yourself.`
            : ""}
      </span>
    </Button>
  )
}

export { CopyButton }
