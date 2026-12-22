import { useState } from "react"
import { api, unwrap } from "@/api/client"
import type { AuthStatus } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"

export function CodeStep({ challenge, onSignedIn }: { challenge: string; onSignedIn: (me: AuthStatus) => void }) {
  const [code, setCode] = useState("")
  const [recovery, setRecovery] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await unwrap(api.POST("/api/v1/auth/login/totp", { body: { challenge_token: challenge, code } }))
      onSignedIn(await unwrap(api.GET("/api/v1/auth/status")))
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not sign in")
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="code">{recovery ? "Recovery code" : "Code from your authenticator app"}</Label>
        <Input
          id="code"
          key={recovery ? "recovery" : "totp"}
          autoComplete="one-time-code"
          inputMode={recovery ? "text" : "numeric"}
          placeholder={recovery ? "xxxxx-xxxxx" : "123456"}
          autoFocus
          required
          value={code}
          onChange={(e) => setCode(e.target.value)}
        />
      </div>
      {error && <p className="text-sm text-destructive">{error}</p>}
      <Button type="submit" disabled={busy || !code} className="h-9">
        {busy ? "Checking…" : "Continue"}
      </Button>
      <button
        type="button"
        className="text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
        onClick={() => {
          setRecovery(!recovery)
          setCode("")
          setError(null)
        }}
      >
        {recovery ? "Use the authenticator app instead" : "Lost your phone? Use a recovery code"}
      </button>
    </form>
  )
}
