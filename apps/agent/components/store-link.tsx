"use client"

import {
  Download04Icon,
  QrCodeIcon,
  WhatsappIcon,
} from "@hugeicons/core-free-icons"

import { Button } from "@workspace/ui/components/button"
import { CopyButton } from "@workspace/ui/components/copy-button"
import {
  Dialog,
  DialogBody,
  DialogFooter,
  DialogHeader,
  DialogPopup,
  DialogTrigger,
} from "@workspace/ui/components/dialog"
import { Icon } from "@workspace/ui/components/icon"

export function whatsappShare(url: string): string {
  const text = `Buy your WAEC result checker here. Pay with Mobile Money and get it by SMS: ${url}`
  return `https://wa.me/?text=${encodeURIComponent(text)}`
}

/** The store's address and the three ways to hand it to a buyer. */
export function StoreLink({ url, qr }: { url: string; qr: string | null }) {
  return (
    <div className="flex flex-col gap-4">
      <a
        className="w-fit max-w-full text-link text-lg font-medium break-words focus-ring"
        href={url}
        rel="noopener noreferrer"
        target="_blank"
      >
        {url.replace(/^https?:\/\//, "")}
        <span className="sr-only"> (opens your store)</span>
      </a>
      <div className="grid grid-cols-3 gap-2 sm:flex [&>*]:px-3">
        <CopyButton label="store link" value={url}>
          Copy link
        </CopyButton>
        <Button
          render={
            <a
              href={whatsappShare(url)}
              rel="noopener noreferrer"
              target="_blank"
            />
          }
          variant="outline"
        >
          <Icon icon={WhatsappIcon} />
          Share
        </Button>
        {qr ? (
          <Dialog>
            <DialogTrigger render={<Button variant="outline" />}>
              <Icon icon={QrCodeIcon} />
              QR code
            </DialogTrigger>
            <DialogPopup>
              <DialogHeader
                description="Print it, or show it on your phone. Scanning it opens your store."
                title="QR code"
              />
              <DialogBody className="items-center">
                {/* eslint-disable-next-line @next/next/no-img-element -- a data URL made on our server */}
                <img
                  alt="QR code that opens your store"
                  className="size-64 rounded-md border bg-white"
                  src={qr}
                />
              </DialogBody>
              <DialogFooter>
                <Button
                  render={<a download="dashchecker-store-qr.png" href={qr} />}
                >
                  <Icon icon={Download04Icon} />
                  Download
                </Button>
              </DialogFooter>
            </DialogPopup>
          </Dialog>
        ) : null}
      </div>
    </div>
  )
}
