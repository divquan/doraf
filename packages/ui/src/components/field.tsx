import * as React from "react"

import { Label } from "@workspace/ui/components/label"
import { cn } from "@workspace/ui/lib/utils"

/** Fields of one form, or of one part of it. */
function FieldGroup({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      className={cn("flex w-full flex-col gap-4", className)}
      data-slot="field-group"
      {...props}
    />
  )
}

/** A label, its control, and what the person needs to know, in that order. */
function Field({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      className={cn("flex w-full min-w-0 flex-col gap-2", className)}
      data-slot="field"
      {...props}
    />
  )
}

/** `optional` says so in the label; required fields are never marked. */
function FieldLabel({
  className,
  optional = false,
  children,
  ...props
}: React.ComponentProps<typeof Label> & { optional?: boolean }) {
  return (
    <Label className={className} data-slot="field-label" {...props}>
      {children}
      {optional ? (
        <span className="font-normal text-muted-foreground">Optional</span>
      ) : null}
    </Label>
  )
}

function FieldDescription({ className, ...props }: React.ComponentProps<"p">) {
  return (
    <p
      className={cn("text-pretty text-muted-foreground", className)}
      data-slot="field-description"
      {...props}
    />
  )
}

function FieldError({
  className,
  children,
  ...props
}: React.ComponentProps<"p">) {
  if (!children) return null
  return (
    <p
      className={cn("text-pretty text-destructive", className)}
      data-slot="field-error"
      role="alert"
      {...props}
    >
      {children}
    </p>
  )
}

export { Field, FieldDescription, FieldError, FieldGroup, FieldLabel }
