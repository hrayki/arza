import { useState, type ReactNode } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Password } from "@/components/ui/password"

const shortestPassword = 8

export function AuthForm({
  action,
  busyLabel,
  asksName,
  chooses,
  onSend,
}: {
  action: string
  busyLabel: string
  asksName?: boolean
  chooses?: boolean
  onSend: (typed: { username: string; password: string }) => Promise<void>
}) {
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  return (
    <Sending action={action} busyLabel={busyLabel} onSend={() => onSend({ username, password })}>
      {asksName && (
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="username">Username</Label>
          <Input
            id="username"
            autoComplete="username"
            autoCapitalize="none"
            autoCorrect="off"
            autoFocus
            required
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
        </div>
      )}
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="password">Password</Label>
        <Password
          id="password"
          autoComplete={chooses ? "new-password" : "current-password"}
          autoFocus={!asksName}
          required
          minLength={chooses ? shortestPassword : undefined}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {chooses && <p className="text-[13px] text-muted-foreground">At least {shortestPassword} characters.</p>}
      </div>
    </Sending>
  )
}

export function Sending({
  action,
  busyLabel,
  onSend,
  children,
}: {
  action: string
  busyLabel: string
  onSend: () => Promise<void>
  children: ReactNode
}) {
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        setBusy(true)
        setError(null)
        onSend().then(
          () => setBusy(false),
          (err: unknown) => {
            setError(err instanceof Error ? err.message : "Something went wrong")
            setBusy(false)
          },
        )
      }}
    >
      {children}
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      )}
      <Button type="submit" disabled={busy} className="max-md:h-11">
        {busy ? busyLabel : action}
      </Button>
    </form>
  )
}

export const footerLink =
  "relative font-medium text-foreground underline-offset-4 hover:underline max-md:before:absolute max-md:before:-inset-3"
