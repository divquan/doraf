"use client"

import { useState } from "react"

import { Checkbox } from "@workspace/ui/components/checkbox"
import { Input } from "@workspace/ui/components/input"

export interface AgentChoice {
  id: string
  name: string
  phoneMask: string
}

/** From this many agents on, a person looks for a name instead of reading. */
const MANY = 8

/** Chooses whose stores sell a batch of test vouchers. */
export function TestAgents({
  agents,
  chosen,
  onChange,
}: {
  agents: AgentChoice[]
  chosen: string[]
  onChange: (chosen: string[]) => void
}) {
  const [query, setQuery] = useState("")
  // Those already chosen come first, and stay there while others are picked.
  const [before] = useState(chosen)
  const wanted = query.trim().toLowerCase()
  const found = agents
    .filter(
      ({ name, phoneMask }) =>
        name.toLowerCase().includes(wanted) || phoneMask.includes(wanted)
    )
    .sort(
      (a, b) => Number(before.includes(b.id)) - Number(before.includes(a.id))
    )

  if (agents.length === 0) {
    return (
      <p className="text-muted-foreground">
        Nobody has registered as an agent yet.
      </p>
    )
  }
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-2 font-medium">Agents who can sell them</legend>
      {agents.length >= MANY ? (
        <Input
          aria-label="Search agents"
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Name or last digits of the phone"
          type="search"
          value={query}
        />
      ) : null}
      <div className="flex max-h-64 flex-col divide-y overflow-y-auto rounded-md border">
        {found.length === 0 ? (
          <p className="p-3 text-muted-foreground">
            No agent matches “{query.trim()}”
          </p>
        ) : null}
        {found.map(({ id, name, phoneMask }) => (
          <Checkbox
            checked={chosen.includes(id)}
            className="p-3"
            detail={<span className="tabular-nums">{phoneMask}</span>}
            key={id}
            onChange={(event) =>
              onChange(
                event.target.checked
                  ? [...chosen, id]
                  : chosen.filter((other) => other !== id)
              )
            }
          >
            {name}
          </Checkbox>
        ))}
      </div>
    </fieldset>
  )
}
