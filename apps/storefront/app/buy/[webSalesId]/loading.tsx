import { Spinner } from "@workspace/ui/components/spinner"

export default function StoreLoading() {
  return (
    <main className="flex min-h-svh items-center justify-center">
      <Spinner className="text-muted-foreground" size="lg" />
    </main>
  )
}
