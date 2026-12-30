"use client"

import { useState } from "react"
import Link from "next/link"
import {
  ArrowRight01Icon,
  Search01Icon,
  UserGroupIcon,
} from "@hugeicons/core-free-icons"

import { Badge } from "@workspace/ui/components/badge"
import { Button } from "@workspace/ui/components/button"
import { Card } from "@workspace/ui/components/card"
import { Empty } from "@workspace/ui/components/empty"
import { Icon } from "@workspace/ui/components/icon"
import { Input } from "@workspace/ui/components/input"
import { List, ListRow } from "@workspace/ui/components/list"
import { count } from "@workspace/ui/lib/format"

import { type AgentSummary } from "@/lib/types"

const AT_ONCE = 25

export function AgentsList({ agents }: { agents: AgentSummary[] }) {
  const [query, setQuery] = useState("")
  const [shown, setShown] = useState(AT_ONCE)
  const wanted = query.trim().toLowerCase()
  const found = agents.filter(
    (agent) =>
      agent.name.toLowerCase().includes(wanted) ||
      agent.phoneMask.includes(wanted)
  )

  if (agents.length === 0) {
    return (
      <Card flush>
        <Empty icon={UserGroupIcon} title="No agents yet">
          People who register as agents show up here.
        </Empty>
      </Card>
    )
  }
  return (
    <div className="flex flex-col gap-4">
      <div className="relative max-w-sm">
        <Icon
          className="pointer-events-none absolute inset-y-0 left-3 my-auto text-muted-foreground"
          icon={Search01Icon}
        />
        <Input
          aria-label="Search agents"
          className="pl-8"
          onChange={(event) => {
            setQuery(event.target.value)
            setShown(AT_ONCE)
          }}
          placeholder="Name or last digits of the phone"
          type="search"
          value={query}
        />
      </div>
      <Card flush>
        {found.length === 0 ? (
          <Empty title={`No agent matches “${query.trim()}”`} />
        ) : (
          <List>
            {found.slice(0, shown).map((agent) => (
              <ListRow
                aside={
                  <span className="flex h-5 items-center gap-3">
                    {agent.overrideCount > 0 ? (
                      <span className="hidden text-muted-foreground sm:inline">
                        {count(agent.overrideCount, "special price")}
                      </span>
                    ) : null}
                    {agent.status === "ACTIVE" ? null : (
                      <Badge variant="destructive">Suspended</Badge>
                    )}
                    <Icon
                      className="text-muted-foreground"
                      icon={ArrowRight01Icon}
                      size="md"
                    />
                  </span>
                }
                className="relative transition-colors hover:bg-accent"
                detail={<span className="tabular-nums">{agent.phoneMask}</span>}
                key={agent.id}
                title={
                  <Link
                    className="rounded-sm focus-ring after:absolute after:inset-0"
                    href={`/agents/${agent.id}`}
                  >
                    {agent.name}
                  </Link>
                }
              />
            ))}
          </List>
        )}
        {found.length > shown ? (
          <div className="border-t px-4 py-3 sm:px-6">
            <Button
              onClick={() => setShown(shown + AT_ONCE)}
              size="sm"
              variant="outline"
            >
              Show more
            </Button>
          </div>
        ) : null}
      </Card>
    </div>
  )
}
