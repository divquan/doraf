import { Badge } from "@workspace/ui/components/badge"

import { type Batch } from "@/lib/types"

/** Says when a batch is not normal stock. */
export function BatchBadges({ batch }: { batch: Batch }) {
  return (
    <>
      {batch.isTest ? <Badge variant="warning">Test</Badge> : null}
      {batch.removedAt ? <Badge>Off sale</Badge> : null}
    </>
  )
}
