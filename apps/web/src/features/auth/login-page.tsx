import { useQueryClient } from "@tanstack/react-query"
import { useNavigate, useSearch } from "@tanstack/react-router"
import { useEffect, useState } from "react"
import { api, unwrap } from "@/api/client"
import type { AuthStatus } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { WaitingWords } from "@/components/sign-out"
import { signedIn as rememberSignedIn } from "@/lib/session"
import { AuthLayout } from "./auth-layout"
import { CodeStep } from "./code-step"
import { goOn } from "./use-auth-config"

export function LoginPage() {
  const { next } = useSearch({ from: "/login" })
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [challenge, setChallenge] = useState<string | null>(null)

  useEffect(() => qc.clear(), [qc])

  const signedIn = (me: AuthStatus) => {
    rememberSignedIn(qc, me)
    void navigate(goOn(next))
  }

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const res = await unwrap(api.POST("/api/v1/auth/login", { body: { username, password } }))
      if (res.challenge_token) {
        setChallenge(res.challenge_token)
        setBusy(false)
      } else {
        signedIn(await unwrap(api.GET("/api/v1/auth/status")))
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not sign in")
      setBusy(false)
    }
  }

  if (challenge) {
    return (
      <AuthLayout
        title="Two-factor sign-in"
        footer={
          <button className="font-medium text-foreground underline-offset-4 hover:underline" onClick={() => setChallenge(null)}>
            Back to sign in
          </button>
        }
      >
        <CodeStep challenge={challenge} onSignedIn={signedIn} />
      </AuthLayout>
    )
  }

  return (
    <AuthLayout
      title="Sign in to Arza"
      footer={
        <>
          Forgot your password? Run <code className="font-mono text-xs">arza reset-password</code> on the server for a reset link.
        </>
      }
    >
      <WaitingWords />
      <form onSubmit={submit} className="flex flex-col gap-4">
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
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="password">Password</Label>
          <Input
            id="password"
            type="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </div>
        {error && <p className="text-sm text-destructive">{error}</p>}
        <Button type="submit" disabled={busy} className="h-9">
          {busy ? "Signing in…" : "Sign in"}
        </Button>
      </form>
    </AuthLayout>
  )
}
