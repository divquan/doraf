"use client"

import { type FormEvent, type ReactNode, useState } from "react"

import { Alert } from "@workspace/ui/components/alert"
import { Button } from "@workspace/ui/components/button"
import {
  Dialog,
  DialogBody,
  DialogClose,
  DialogFooter,
  DialogHeader,
  DialogPopup,
} from "@workspace/ui/components/dialog"
import {
  Field,
  FieldDescription,
  FieldLabel,
} from "@workspace/ui/components/field"
import { Input } from "@workspace/ui/components/input"
import { messageOf } from "@workspace/ui/lib/request"

/**
 * What a dialog is about. It is kept while the dialog closes, so that its text
 * does not vanish before the dialog does.
 */
export function useDialog<T>() {
  const [state, setState] = useState<{ subject: T | null; open: boolean }>({
    subject: null,
    open: false,
  })
  return {
    ...state,
    show: (subject: T) => setState({ subject, open: true }),
    close: () => setState((current) => ({ ...current, open: false })),
  }
}

interface ActionFormProps {
  title: ReactNode
  description?: ReactNode
  /** The verb on the button. */
  confirm: string
  destructive?: boolean
  /** Asks why, for the audit history. The least length is the API's. */
  reason?: { least: number; optional?: boolean; label?: string }
  /** Whether the fields in `children` are filled in. */
  ready?: boolean
  children?: ReactNode
  /** Throws with a message for the person when it did not work. */
  onConfirm: (reason: string) => Promise<void>
}

/** Mounted with the popup, so that it starts empty every time. */
export function ActionForm({
  title,
  description,
  confirm,
  destructive = false,
  reason,
  ready = true,
  children,
  onConfirm,
}: ActionFormProps) {
  const [why, setWhy] = useState("")
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const explained =
    !reason ||
    (reason.optional && why.trim() === "") ||
    why.trim().length >= reason.least

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!ready || !explained) return
    setPending(true)
    setError(null)
    try {
      await onConfirm(why.trim())
    } catch (cause) {
      setError(messageOf(cause))
    } finally {
      setPending(false)
    }
  }

  const fields = Boolean(error || children || reason)
  return (
    <>
      <DialogHeader description={description} title={title} />
      <form onSubmit={submit}>
        {fields ? (
          <DialogBody>
            {error ? <Alert variant="destructive">{error}</Alert> : null}
            {children}
            {reason ? (
              <Field>
                <FieldLabel htmlFor="reason" optional={reason.optional}>
                  {reason.label ?? "Reason"}
                </FieldLabel>
                <Input
                  aria-describedby="reason-help"
                  autoComplete="off"
                  id="reason"
                  maxLength={500}
                  onChange={(event) => setWhy(event.target.value)}
                  value={why}
                />
                <FieldDescription id="reason-help">
                  Kept in the audit history.
                </FieldDescription>
              </Field>
            ) : null}
          </DialogBody>
        ) : (
          <div className="h-6" />
        )}
        <DialogFooter>
          <DialogClose
            render={
              <Button disabled={pending} type="button" variant="outline" />
            }
          >
            Go back
          </DialogClose>
          <Button
            disabled={!ready || !explained}
            pending={pending}
            type="submit"
            variant={destructive ? "destructive" : "default"}
          >
            {confirm}
          </Button>
        </DialogFooter>
      </form>
    </>
  )
}

/** One decision: what will happen, why, and the verb that does it. */
export function ActionDialog({
  open,
  onClose,
  ...form
}: ActionFormProps & { open: boolean; onClose: () => void }) {
  return (
    <Dialog onOpenChange={(next) => (next ? undefined : onClose())} open={open}>
      <DialogPopup>
        <ActionForm {...form} />
      </DialogPopup>
    </Dialog>
  )
}
