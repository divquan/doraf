import * as React from "react"

import { cn } from "@workspace/ui/lib/utils"

/**
 * For comparing like things on a wide screen. Lives in a flush card. A table
 * that a phone also needs is paired with a `List` (`md:hidden`).
 */
function Table({ className, ...props }: React.ComponentProps<"table">) {
  return (
    <div className="relative w-full overflow-x-auto" data-slot="table">
      <table className={cn("w-full text-sm", className)} {...props} />
    </div>
  )
}

function TableHeader(props: React.ComponentProps<"thead">) {
  return <thead {...props} />
}

function TableBody({ className, ...props }: React.ComponentProps<"tbody">) {
  return <tbody className={cn("divide-y border-t", className)} {...props} />
}

function TableRow({ className, ...props }: React.ComponentProps<"tr">) {
  return <tr className={cn("align-top", className)} {...props} />
}

function TableHead({
  className,
  numeric = false,
  ...props
}: React.ComponentProps<"th"> & { numeric?: boolean }) {
  return (
    <th
      className={cn(
        "h-10 px-2 text-left align-middle text-xs font-medium whitespace-nowrap text-muted-foreground first:pl-4 last:pr-4 sm:px-4 sm:first:pl-6 sm:last:pr-6",
        numeric && "text-right",
        className
      )}
      scope="col"
      {...props}
    />
  )
}

function TableCell({
  className,
  numeric = false,
  ...props
}: React.ComponentProps<"td"> & { numeric?: boolean }) {
  return (
    <td
      className={cn(
        "px-2 py-3 first:pl-4 last:pr-4 sm:px-4 sm:first:pl-6 sm:last:pr-6",
        numeric && "text-right whitespace-nowrap",
        className
      )}
      {...props}
    />
  )
}

export { Table, TableBody, TableCell, TableHead, TableHeader, TableRow }
