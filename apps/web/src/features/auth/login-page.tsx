import { useQueryClient } from "@tanstack/react-query"
import { useNavigate, useSearch } from "@tanstack/react-router"
import { useEffect, useState } from "react"
import { api, unwrap } from "@/api/client"
import { WaitingWords } from "@/components/sign-out"
import { signedIn } from "@/lib/session"
import { AuthForm, footerLink } from "./auth-form"
import { AuthLayout } from "./auth-layout"
import { CodeStep } from "./code-step"
import { goOn } from "./use-auth-config"

export function LoginPage() {
  const { next } = useSearch({ from: "/login" })
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [challenge, setChallenge] = useState<string | null>(null)

  useEffect(() => qc.clear(), [qc])

  const enter = async () => {
    signedIn(qc, await unwrap(api.GET("/api/v1/auth/status")))
    void navigate(goOn(next))
  }

  if (challenge) {
    return (
      <AuthLayout
        title="Two-factor sign-in"
        footer={
          <button className={footerLink} onClick={() => setChallenge(null)}>
            Back to sign in
          </button>
        }
      >
        <CodeStep challenge={challenge} onSignedIn={enter} />
      </AuthLayout>
    )
  }

  return (
    <AuthLayout
      title="Sign in to Arza"
      footer={
        <>
          Forgot your password? Run <code className="font-mono text-xs whitespace-nowrap">arza reset-password</code> on the server for a
          reset link.
        </>
      }
    >
      <WaitingWords />
      <AuthForm
        action="Sign in"
        busyLabel="Signing in…"
        asksName
        onSend={async (body) => {
          const { challenge_token } = await unwrap(api.POST("/api/v1/auth/login", { body }))
          if (challenge_token) setChallenge(challenge_token)
          else await enter()
        }}
      />
    </AuthLayout>
  )
}
