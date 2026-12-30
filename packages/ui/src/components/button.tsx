"use client"

import { Button as ButtonPrimitive } from "@base-ui/react/button"
import { cva, type VariantProps } from "class-variance-authority"

import { Spinner } from "@workspace/ui/components/spinner"
import { cn } from "@workspace/ui/lib/utils"

const buttonVariants = cva(
  "inline-flex shrink-0 items-center justify-center gap-2 rounded-md border border-transparent font-medium whitespace-nowrap focus-ring transition-colors select-none disabled:pointer-events-none disabled:opacity-50 data-disabled:pointer-events-none data-disabled:opacity-50",
  {
    variants: {
      variant: {
        /** The one thing this view is for. At most one per view. */
        default: "bg-primary text-primary-foreground hover:bg-primary-hover",
        /** Every other action. */
        outline:
          "border-input bg-card text-foreground hover:bg-accent aria-expanded:bg-accent",
        /** Actions inside rows, toolbars and navigation. */
        ghost: "hover:bg-accent aria-expanded:bg-accent",
        /** Only the confirming button of something that cannot be undone. */
        destructive: "bg-destructive text-card hover:bg-destructive-hover",
        /** An action that reads as part of a sentence. */
        link: "h-auto! rounded-sm px-0! underline decoration-input underline-offset-4 hover:decoration-current",
      },
      size: {
        /** 32px. Dense desktop rows only; keeps a 44px touch target. */
        sm: "touch-target h-8 px-3 text-sm",
        /** 40px. */
        default: "h-10 px-4 text-sm",
        /** 48px. The main action of a phone screen or a checkout. */
        lg: "h-12 px-6 text-base",
        icon: "touch-target size-10",
        "icon-sm": "touch-target size-8",
      },
    },
    defaultVariants: { variant: "default", size: "default" },
  }
)

function Button({
  className,
  variant,
  size,
  nativeButton,
  pending = false,
  disabled,
  children,
  ...props
}: ButtonPrimitive.Props &
  VariantProps<typeof buttonVariants> & {
    /** Shows a spinner, keeps the label, and blocks a second press. */
    pending?: boolean
  }) {
  const isNative = nativeButton ?? (props.render ? false : undefined)
  return (
    <ButtonPrimitive
      aria-busy={pending || undefined}
      className={cn(buttonVariants({ variant, size }), className)}
      data-slot="button"
      disabled={disabled || pending}
      {...(isNative !== undefined ? { nativeButton: isNative } : {})}
      {...props}
    >
      {pending ? <Spinner /> : null}
      {children}
    </ButtonPrimitive>
  )
}

export { Button, buttonVariants }
