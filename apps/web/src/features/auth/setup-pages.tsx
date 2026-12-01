import { useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { useEffect, useState } from "react"
import { api, unwrap, type Me } from "@/api/client"
import { keys } from "@/api/hooks"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { AuthLayout } from "./auth-layout"
import { startPage } from "./use-auth-config"

const toSignIn = (
  <Link to="/login" className="font-medium text-foreground underline-offset-4 hover:underline">
    Go to sign in
  </Link>
)

function PasswordForm({
  submitLabel,
  onSubmit,
  after = startPage,
}: {
  submitLabel: string
  onSubmit: (password: string, username: string) => Promise<Me>
  after?: string
}) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const minLength = 8

  const signedIn = (me: Me) => {
    qc.clear()
    qc.setQueryData(keys.me, me)
    navigate({ to: after })
  }

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      signedIn(await onSubmit(password, username))
    } catch (err) {
      setError(err instanceof Error ? err.message : "Something went wrong")
      setBusy(false)
    }
  }

  return (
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
          autoComplete="new-password"
          required
          minLength={minLength}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        <p className="text-xs text-muted-foreground">At least {minLength} characters.</p>
      </div>
      {error && <p className="text-sm text-destructive">{error}</p>}
      <Button type="submit" disabled={busy} className="h-9">
        {busy ? "Saving…" : submitLabel}
      </Button>
    </form>
  )
}

export function SetupPage() {
  const { token } = useParams({ strict: false }) as { token?: string }
  const [valid, setValid] = useState(false)
  const [linkError, setLinkError] = useState<string | null>(null)

  useEffect(() => {
    if (!token) {
      setLinkError("This link is incomplete. Copy the whole setup link and try again.")
      return
    }
    unwrap(api.GET("/api/v1/auth/invite/{token}", { params: { path: { token } } }))
      .then(() => setValid(true))
      .catch((err) => setLinkError(err instanceof Error ? err.message : "This link is not valid"))
  }, [token])

  if (linkError) {
    return (
      <AuthLayout title="Link not valid" footer={toSignIn}>
        <p className="text-center text-sm text-muted-foreground">
          {linkError.replace(/\.$/, "")}. If Arza isn't set up yet, run <code className="font-mono text-xs">arza invite</code> on the server
          for a new link.
        </p>
      </AuthLayout>
    )
  }

  return (
    <AuthLayout title="Set up Arza">
      {valid && (
        <PasswordForm
          submitLabel="Finish setup"
          onSubmit={async (password, username) => {
            await unwrap(api.POST("/api/v1/auth/invite/accept", { body: { token: token!, username, password } }))
            return unwrap(api.GET("/api/v1/auth/status"))
          }}
        />
      )}
    </AuthLayout>
  )
}
