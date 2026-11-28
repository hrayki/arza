import { useState } from "react"
import { useNavigate } from "@tanstack/react-router"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { Seal } from "@/components/seal"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"

export function LoginPage() {
  const navigate = useNavigate()
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [challenge, setChallenge] = useState("")
  const [code, setCode] = useState("")
  const [busy, setBusy] = useState(false)

  const next = new URLSearchParams(window.location.search).get("next") || "/"

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      if (challenge) {
        await unwrap(api.POST("/api/v1/auth/login/totp", { body: { challenge_token: challenge, code } }))
        window.location.assign(next)
        return
      }
      const res = await unwrap(api.POST("/api/v1/auth/login", { body: { username, password } }))
      if (res.two_factor && res.challenge_token) {
        setChallenge(res.challenge_token)
        return
      }
      window.location.assign(next)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Sign in failed")
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex min-h-dvh items-center justify-center bg-background p-4">
      <div className="w-full max-w-sm rounded-2xl border bg-card p-6">
        <div className="mb-6 flex items-center gap-2.5">
          <Seal className="size-7" />
          <h1 className="font-serif text-[24px] font-medium">Sign in to Arza</h1>
        </div>
        <form onSubmit={onSubmit} className="space-y-4">
          {!challenge ? (
            <>
              <div className="space-y-1.5">
                <Label htmlFor="username">Username</Label>
                <Input
                  id="username"
                  autoComplete="username"
                  autoCapitalize="none"
                  autoCorrect="off"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  required
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="password">Password</Label>
                <Input
                  id="password"
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
              </div>
            </>
          ) : (
            <div className="space-y-1.5">
              <Label htmlFor="totp">Authenticator or recovery code</Label>
              <Input id="totp" autoFocus value={code} onChange={(e) => setCode(e.target.value)} required />
            </div>
          )}
          <Button type="submit" className="w-full" disabled={busy}>
            {busy ? "Signing in..." : challenge ? "Verify" : "Sign in"}
          </Button>
          {challenge && (
            <Button type="button" variant="ghost" className="w-full" onClick={() => void navigate({ to: "/login" })}>
              Back
            </Button>
          )}
        </form>
      </div>
    </div>
  )
}

export function JoinPage({ token }: { token: string }) {
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [busy, setBusy] = useState(false)

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await unwrap(api.POST("/api/v1/auth/invite/accept", { body: { token, username, password } }))
      window.location.assign("/")
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Could not create account")
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex min-h-dvh items-center justify-center bg-background p-4">
      <div className="w-full max-w-sm rounded-2xl border bg-card p-6">
        <div className="mb-6 flex items-center gap-2.5">
          <Seal className="size-7" />
          <h1 className="font-serif text-[24px] font-medium">Create your account</h1>
        </div>
        <form onSubmit={onSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <Label htmlFor="join-username">Username</Label>
            <Input
              id="join-username"
              autoComplete="username"
              autoCapitalize="none"
              autoCorrect="off"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              required
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="join-password">Password (at least 8 characters)</Label>
            <Input
              id="join-password"
              type="password"
              autoComplete="new-password"
              minLength={8}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
          </div>
          <Button type="submit" className="w-full" disabled={busy}>
            {busy ? "Creating..." : "Create account"}
          </Button>
        </form>
      </div>
    </div>
  )
}

export function OAuthConsentPage() {
  const [busy, setBusy] = useState(false)
  const params = new URLSearchParams(window.location.search)
  const clientId = params.get("client_id") ?? ""
  const redirectUri = params.get("redirect_uri") ?? ""
  const scope = params.get("scope") || "write"
  const state = params.get("state") ?? ""
  const codeChallenge = params.get("code_challenge") ?? ""

  const approve = async () => {
    setBusy(true)
    try {
      const res = await fetch("/oauth/authorize", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          client_id: clientId,
          redirect_uri: redirectUri,
          scope,
          state,
          code_challenge: codeChallenge,
        }),
      })
      if (!res.ok) throw new Error(await res.text())
      const data = (await res.json()) as { redirect: string }
      window.location.assign(data.redirect)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Could not authorize client")
      setBusy(false)
    }
  }

  return (
    <div className="flex min-h-dvh items-center justify-center bg-background p-4">
      <div className="w-full max-w-md rounded-2xl border bg-card p-6">
        <div className="mb-4 flex items-center gap-2.5">
          <Seal className="size-7" />
          <h1 className="font-serif text-[24px] font-medium">Allow AI access?</h1>
        </div>
        <p className="text-sm text-muted-foreground">
          An MCP client (<span className="font-medium text-foreground">{clientId}</span>) is asking for{" "}
          <span className="font-medium text-foreground">{scope}</span> access to your Arza library. Locked files and folders stay hidden.
        </p>
        <div className="mt-6 flex justify-end gap-2">
          <Button variant="outline" onClick={() => window.history.back()}>
            Cancel
          </Button>
          <Button onClick={approve} disabled={busy}>
            {busy ? "Allowing..." : "Allow"}
          </Button>
        </div>
      </div>
    </div>
  )
}
