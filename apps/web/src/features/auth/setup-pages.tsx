import { useQueryClient } from "@tanstack/react-query"
import { useNavigate, useParams } from "@tanstack/react-router"
import { api, unwrap } from "@/api/client"
import { signedIn } from "@/lib/session"
import { AuthForm } from "./auth-form"
import { LinkPage } from "./link-page"
import { startPage } from "./use-auth-config"

export function SetupPage() {
  const { token } = useParams({ from: "/join/$token" })
  const navigate = useNavigate()
  const qc = useQueryClient()
  return (
    <LinkPage
      title="Set up Arza"
      link={["setup-link", token]}
      check={() => unwrap(api.GET("/api/v1/auth/invite/{token}", { params: { path: { token } } }))}
      renew={
        <>
          If Arza isn't set up yet, run <code className="font-mono text-xs whitespace-nowrap">arza invite</code> on the server for a new
          one.
        </>
      }
    >
      <p className="-mt-3 text-center text-sm text-pretty text-muted-foreground">
        Choose the name and password you'll sign in with. Arza is for one person: this account is the only one.
      </p>
      <AuthForm
        action="Finish setup"
        busyLabel="Setting up…"
        asksName
        chooses
        onSend={async ({ username, password }) => {
          await unwrap(api.POST("/api/v1/auth/invite/accept", { body: { token, username, password } }))
          signedIn(qc, await unwrap(api.GET("/api/v1/auth/status")))
          void navigate({ to: startPage })
        }}
      />
    </LinkPage>
  )
}
