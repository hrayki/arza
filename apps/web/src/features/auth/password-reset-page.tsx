import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { useEffect, useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { AuthLayout } from "./auth-layout"

const backToSignIn = (
  <Link to="/login" className="font-medium text-foreground underline-offset-4 hover:underline">
    Back to sign in
  </Link>
)

export function ResetPasswordPage() {
  const { token } = useParams({ strict: false }) as { token?: string }
  const navigate = useNavigate()
  const [valid, setValid] = useState(false)
  const [linkError, setLinkError] = useState<string | null>(null)
  const [password, setPassword] = useState("")
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const minLength = 8

  useEffect(() => {
    if (!token) {
      setLinkError("This link is incomplete. Copy the whole link and try again.")
      return
    }
    unwrap(api.GET("/api/v1/auth/reset/{token}", { params: { path: { token } } }))
      .then(() => setValid(true))
      .catch((err) => setLinkError(err instanceof Error ? err.message : "This link is not valid"))
  }, [token])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await unwrap(api.POST("/api/v1/auth/reset", { body: { token: token!, password } }))
      toast.success("Password changed")
      navigate({ to: "/login", search: {} })
    } catch (err) {
      setError(err instanceof Error ? err.message : "Something went wrong")
      setBusy(false)
    }
  }

  if (linkError) {
    return (
      <AuthLayout title="Link not valid" footer={backToSignIn}>
        <p className="text-center text-sm text-muted-foreground">
          {linkError.replace(/\.$/, "")}. Run <code className="font-mono text-xs">arza reset-password</code> on the server for a new one.
        </p>
      </AuthLayout>
    )
  }

  return (
    <AuthLayout title="Choose a new password" footer={backToSignIn}>
      {valid && (
        <form onSubmit={submit} className="flex flex-col gap-4">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="password">Password</Label>
            <Input
              id="password"
              type="password"
              autoComplete="new-password"
              autoFocus
              required
              minLength={minLength}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <p className="text-xs text-muted-foreground">At least {minLength} characters.</p>
          </div>
          {error && <p className="text-sm text-destructive">{error}</p>}
          <Button type="submit" disabled={busy} className="h-9">
            {busy ? "Saving…" : "Save password"}
          </Button>
        </form>
      )}
    </AuthLayout>
  )
}
