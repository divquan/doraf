import * as React from "react"
import { ArrowDown01Icon } from "@hugeicons/core-free-icons"

import { Icon } from "@workspace/ui/components/icon"
import { controlClass } from "@workspace/ui/components/input"
import { cn } from "@workspace/ui/lib/utils"

/** The platform's own picker, dressed like the other controls. */
function NativeSelect({ className, ...props }: React.ComponentProps<"select">) {
  return (
    <div className={cn("relative w-full", className)}>
      <select
        className={cn(controlClass, "appearance-none pr-8")}
        data-slot="native-select"
        {...props}
      />
      <Icon
        className="pointer-events-none absolute inset-y-0 right-3 my-auto text-muted-foreground"
        icon={ArrowDown01Icon}
      />
    </div>
  )
}

function NativeSelectOption({
  className,
  ...props
}: React.ComponentProps<"option">) {
  return (
    <option
      className={cn("bg-popover text-foreground", className)}
      {...props}
    />
  )
}

export { NativeSelect, NativeSelectOption }
