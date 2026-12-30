"use client"

import * as React from "react"
import { Dialog as DialogPrimitive } from "@base-ui/react/dialog"
import { Cancel01Icon } from "@hugeicons/core-free-icons"

import { Icon } from "@workspace/ui/components/icon"
import { cn } from "@workspace/ui/lib/utils"

const Dialog = DialogPrimitive.Root
const DialogTrigger = DialogPrimitive.Trigger
const DialogClose = DialogPrimitive.Close

/**
 * A sheet from the bottom on a phone, a centred dialog from `sm` up. The title
 * and the actions stay in place and the body scrolls.
 */
function DialogPopup({
  className,
  children,
  size = "md",
  dismissible = true,
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Popup> & {
  size?: "md" | "lg"
  dismissible?: boolean
}) {
  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Backdrop className="fixed inset-0 z-50 bg-scrim transition-opacity duration-200 data-[ending-style]:opacity-0 data-[starting-style]:opacity-0" />
      <DialogPrimitive.Viewport className="fixed inset-0 z-50 flex items-end justify-center overflow-hidden sm:items-center sm:p-6">
        <DialogPrimitive.Popup
          className={cn(
            "relative flex max-h-dvh w-full flex-col overflow-y-auto overscroll-contain rounded-t-lg bg-popover shadow-modal transition-[transform,opacity] duration-200 outline-none sm:max-h-full sm:rounded-lg",
            "data-[ending-style]:translate-y-8 data-[ending-style]:opacity-0 data-[starting-style]:translate-y-8 data-[starting-style]:opacity-0 sm:data-[ending-style]:translate-y-2 sm:data-[starting-style]:translate-y-2",
            size === "md" ? "sm:max-w-md" : "sm:max-w-xl",
            className
          )}
          data-slot="dialog"
          {...props}
        >
          {children}
          {dismissible ? (
            <DialogPrimitive.Close className="touch-target absolute! top-4 right-4 flex size-8 items-center justify-center rounded-md text-muted-foreground focus-ring transition-colors hover:bg-accent hover:text-foreground">
              <Icon icon={Cancel01Icon} size="md" />
              <span className="sr-only">Close</span>
            </DialogPrimitive.Close>
          ) : null}
        </DialogPrimitive.Popup>
      </DialogPrimitive.Viewport>
    </DialogPrimitive.Portal>
  )
}

function DialogHeader({
  title,
  description,
  className,
}: {
  title: React.ReactNode
  description?: React.ReactNode
  className?: string
}) {
  return (
    <div className={cn("flex flex-col gap-1 p-6 pr-12 pb-0", className)}>
      <DialogPrimitive.Title className="text-lg font-semibold text-balance">
        {title}
      </DialogPrimitive.Title>
      {description ? (
        <DialogPrimitive.Description className="text-pretty text-muted-foreground">
          {description}
        </DialogPrimitive.Description>
      ) : null}
    </div>
  )
}

function DialogBody({ className, ...props }: React.ComponentProps<"div">) {
  return <div className={cn("flex flex-col gap-4 p-6", className)} {...props} />
}

/** The action that finishes the dialog comes last in the markup. */
function DialogFooter({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      className={cn(
        "sticky bottom-0 flex flex-col-reverse gap-2 border-t bg-popover p-4 sm:flex-row sm:justify-end sm:px-6",
        className
      )}
      {...props}
    />
  )
}

export {
  Dialog,
  DialogBody,
  DialogClose,
  DialogFooter,
  DialogHeader,
  DialogPopup,
  DialogTrigger,
}
