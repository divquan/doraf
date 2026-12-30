"use client"

import { type FormEvent, useState } from "react"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import { Card } from "@workspace/ui/components/card"
import { CopyButton } from "@workspace/ui/components/copy-button"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input } from "@workspace/ui/components/input"
import { Segmented } from "@workspace/ui/components/toggle-group"
import { dateTime } from "@workspace/ui/lib/format"
import { messageOf, send } from "@workspace/ui/lib/request"

import { roleName } from "@/lib/labels"
import { type Role } from "@/lib/types"

interface Invitation {
  name: string
  enrollmentToken: string
  enrollmentExpiresAt: string
}

const what: Record<Role, string> = {
  SUPPORT: "Can look at orders and stock. Cannot change anything.",
  ADMINISTRATOR: "Can do everything, including paying money out.",
}

export function InviteOperator() {
  const [name, setName] = useState("")
  const [role, setRole] = useState<Role>("SUPPORT")
  const [reason, setReason] = useState("")
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [invitation, setInvitation] = useState<Invitation | null>(null)

  async function invite(event: FormEvent) {
    event.preventDefault()
    setError(null)
    setPending(true)
    try {
      const created = await send<Omit<Invitation, "name">>(
        "/api/internal-users",
        { body: { displayName: name.trim(), role, reason: reason.trim() } }
      )
      setInvitation({ ...created, name: name.trim() })
      setName("")
      setRole("SUPPORT")
      setReason("")
    } catch (cause) {
      setError(messageOf(cause))
    } finally {
      setPending(false)
    }
  }

  if (invitation) {
    return (
      <Card>
        <div className="flex flex-col gap-1" role="status">
          <h2 className="text-base">Give {invitation.name} this code</h2>
          <p className="text-pretty text-muted-foreground">
            They enter it on the sign-in page, under “Set up your passkey”. Send
            it privately: whoever uses it first gets the account.
          </p>
        </div>
        <div className="flex flex-col gap-3 rounded-md bg-muted p-4">
          <p className="font-mono text-base break-all select-all">
            {invitation.enrollmentToken}
          </p>
          <p className="text-muted-foreground">
            Works until {dateTime(invitation.enrollmentExpiresAt)}. You will not
            see it again.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <CopyButton
            label="invitation code"
            value={invitation.enrollmentToken}
            variant="default"
          >
            Copy code
          </CopyButton>
          <Button onClick={() => setInvitation(null)} variant="outline">
            Done
          </Button>
        </div>
      </Card>
    )
  }

  return (
    <Card>
      <form onSubmit={invite}>
        <FieldGroup>
          {error ? <Alert variant="destructive">{error}</Alert> : null}
          <Field>
            <FieldLabel htmlFor="name">Name</FieldLabel>
            <Input
              autoComplete="off"
              id="name"
              maxLength={120}
              onChange={(event) => setName(event.target.value)}
              value={name}
            />
          </Field>
          <Field>
            <p className="font-medium">Role</p>
            <Segmented
              label="Role"
              onChange={setRole}
              options={(["SUPPORT", "ADMINISTRATOR"] as const).map((value) => ({
                value,
                label: roleName[value],
              }))}
              value={role}
            />
            <FieldDescription>{what[role]}</FieldDescription>
          </Field>
          <Field>
            <FieldLabel htmlFor="reason">Reason</FieldLabel>
            <Input
              aria-describedby="reason-help"
              autoComplete="off"
              id="reason"
              maxLength={500}
              onChange={(event) => setReason(event.target.value)}
              value={reason}
            />
            <FieldDescription id="reason-help">
              Kept in the audit history.
            </FieldDescription>
          </Field>
          <div>
            <Button
              disabled={name.trim() === "" || reason.trim().length < 5}
              pending={pending}
              type="submit"
            >
              Create invitation
            </Button>
          </div>
        </FieldGroup>
      </form>
    </Card>
  )
}
