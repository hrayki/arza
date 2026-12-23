import { useNavigate, useParams } from "@tanstack/react-router"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { AuthForm } from "./auth-form"
import { LinkPage } from "./link-page"

export function ResetPasswordPage() {
  const { token } = useParams({ from: "/reset/$token" })
  const navigate = useNavigate()
  return (
    <LinkPage
      title="Choose a new password"
      link={["reset-link", token]}
      check={() => unwrap(api.GET("/api/v1/auth/reset/{token}", { params: { path: { token } } }))}
      renew={
        <>
          Run <code className="font-mono text-xs whitespace-nowrap">arza reset-password</code> on the server for a new one.
        </>
      }
    >
      <AuthForm
        action="Save password"
        busyLabel="Saving…"
        chooses
        onSend={async ({ password }) => {
          await unwrap(api.POST("/api/v1/auth/reset", { body: { token, password } }))
          toast.success("Password changed")
          void navigate({ to: "/login", search: {} })
        }}
      />
    </LinkPage>
  )
}
