"use client"

import { useState } from "react"
import { useRouter } from "next/navigation"
import { Alert02Icon } from "@hugeicons/core-free-icons"

import { Alert } from "@workspace/ui/components/alert"
import { Tick } from "@workspace/ui/components/brand"
import { Button } from "@workspace/ui/components/button"
import { Card, Section } from "@workspace/ui/components/card"
import { Icon } from "@workspace/ui/components/icon"
import { List, ListRow } from "@workspace/ui/components/list"
import { count, dateTime } from "@workspace/ui/lib/format"
import { messageOf, send } from "@workspace/ui/lib/request"

import { checkText } from "@/lib/labels"
import { type SystemCheck } from "@/lib/types"

/** What the API checks about its own books every time this page opens. */
export function SystemChecks({ checks }: { checks: SystemCheck[] }) {
  const router = useRouter()
  const [pending, setPending] = useState(false)
  const [result, setResult] = useState<
    { text: string; failed: boolean } | undefined
  >()

  async function retry() {
    setPending(true)
    setResult(undefined)
    try {
      const { requeuedCount = 0 } = await send<{ requeuedCount?: number }>(
        "/api/reporting/requeue-outbox"
      )
      setResult({
        text: `${count(requeuedCount, "task")} started again.`,
        failed: false,
      })
      router.refresh()
    } catch (cause) {
      setResult({ text: messageOf(cause), failed: true })
    } finally {
      setPending(false)
    }
  }

  return (
    <Section title="System checks">
      {result ? (
        <Alert variant={result.failed ? "destructive" : "success"}>
          {result.text}
        </Alert>
      ) : null}
      <Card flush>
        <List>
          {checks.map((check) => {
            const failed = check.status === "FAIL"
            const stuck = check.stuckEvents ?? []
            return (
              <ListRow
                aside={
                  failed && stuck.length > 0 ? (
                    <Button
                      onClick={retry}
                      pending={pending}
                      size="sm"
                      variant="outline"
                    >
                      Try again
                    </Button>
                  ) : undefined
                }
                key={check.code}
                leading={
                  <span className="flex h-5 items-center">
                    {failed ? (
                      <Icon className="text-destructive" icon={Alert02Icon} />
                    ) : (
                      <Tick />
                    )}
                  </span>
                }
                title={checkText(check)}
              >
                {stuck.length > 0 ? (
                  <ul className="flex flex-col gap-2 pl-6 text-muted-foreground">
                    {stuck.map((event) => (
                      <li key={event.id}>
                        <span className="font-mono text-xs text-foreground">
                          {event.eventType}
                        </span>{" "}
                        since {dateTime(event.createdAt)}
                        {event.lastError ? `: ${event.lastError}` : null}
                      </li>
                    ))}
                  </ul>
                ) : null}
              </ListRow>
            )
          })}
        </List>
      </Card>
    </Section>
  )
}
