import { Logo } from "@workspace/ui/components/brand"
import { Card } from "@workspace/ui/components/card"

/** The frame of the two pages someone sees before signing in. */
export function AuthPage({
  title,
  description,
  footer,
  children,
}: {
  title: string
  description: string
  footer: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <main className="mx-auto flex min-h-svh w-full max-w-md flex-col gap-8 px-4 py-8 sm:justify-center">
      <Logo className="self-start" size="md" />
      <Card>
        <div className="flex flex-col gap-1">
          <h1 className="text-xl">{title}</h1>
          <p className="text-pretty text-muted-foreground">{description}</p>
        </div>
        {children}
      </Card>
      <p className="text-muted-foreground">{footer}</p>
    </main>
  )
}
