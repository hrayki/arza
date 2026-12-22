import { useMutation, useQuery } from "@tanstack/react-query"
import { useState } from "react"
import { api, ApiError, unwrap } from "@/api/client"
import type { Scope } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { AuthLayout } from "./auth-layout"

export function ConnectPage() {
  const q = new URLSearchParams(window.location.search)
  const ask = {
    client_id: q.get("client_id") ?? "",
    redirect_uri: q.get("redirect_uri") ?? "",
    scope: q.get("scope") ?? "",
    state: q.get("state") ?? "",
    code_challenge: q.get("code_challenge") ?? "",
  }
  const scopes = ask.scope.split(" ").filter(Boolean)
  const readOnly = scopes.length > 0 && !scopes.includes("write")
  const target = URL.parse(ask.redirect_uri)
  const returnsTo = target?.host || (target ? `${target.protocol}${target.pathname}` : ask.redirect_uri)
  const [declined, setDeclined] = useState(false)
  const { data: client, error: unknown } = useQuery({
    queryKey: ["oauth-client", ask.client_id],
    queryFn: () => unwrap(api.GET("/api/v1/oauth/clients/{id}", { params: { path: { id: ask.client_id } } })),
    retry: false,
  })
  const [access, setAccess] = useState<Scope | null>(null)
  const level = access ?? (readOnly ? "read" : "write")
  const answer = useMutation({
    mutationFn: () => unwrap(api.POST("/oauth/authorize", { body: { ...ask, scope: level } })),
    onSuccess: ({ redirect }) => {
      if (!safeRedirect(redirect)) throw new Error("This app asked to return to an address Arza won't open.")
      window.location.assign(redirect)
    },
  })

  if (declined)
    return <AuthLayout title="Not connected" footer={`${client?.name ?? "The app"} can't use your library. You can close this tab.`} />

  const error = answer.error ?? unknown
  if (error)
    return (
      <AuthLayout
        title="This sign-in link doesn't work"
        footer={unknown instanceof ApiError ? "Arza doesn't know the app that sent you here. Connect again from the app." : error.message}
      />
    )
  if (!client) return null
  return (
    <AuthLayout
      title={`Connect ${client.name} to Arza`}
      footer="You can sign it out any time in Settings, and undo what it changed in Recent activity."
    >
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-3 text-center text-sm text-muted-foreground">What may it do with your library?</legend>
        {choices.map(({ scope, title, about }) => (
          <label
            key={scope}
            className="flex cursor-pointer items-start gap-3 rounded-xl border bg-card p-4 has-checked:border-foreground has-focus-visible:ring-[3px] has-focus-visible:ring-ring/50"
          >
            <input
              type="radio"
              name="access"
              checked={level === scope}
              onChange={() => setAccess(scope)}
              className="mt-0.5 size-4 shrink-0 accent-foreground"
            />
            <span className="min-w-0">
              <span className="block text-[15px] leading-5 font-medium">{title}</span>
              <span className="mt-0.5 block text-[13px] text-pretty text-muted-foreground">{about}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <p className="text-center text-[13px] text-pretty text-muted-foreground">
        It never sees what you hid from AI. You go back to <span className="font-medium text-foreground">{returnsTo}</span>.
      </p>
      <div className="flex gap-2">
        <Button variant="outline" className="flex-1 max-md:h-11" disabled={answer.isPending} onClick={() => setDeclined(true)}>
          Don't allow
        </Button>
        <Button className="flex-1 max-md:h-11" disabled={answer.isPending} onClick={() => answer.mutate()}>
          {answer.isPending ? "Connecting…" : "Allow"}
        </Button>
      </div>
    </AuthLayout>
  )
}

const choices: { scope: Scope; title: string; about: string }[] = [
  { scope: "write", title: "Read and change", about: "Find and read what's here, and add, change and delete." },
  { scope: "read", title: "Only read", about: "Find and read what's here, and change nothing." },
]

const blockedSchemes = new Set(["javascript:", "data:", "vbscript:", "file:", "blob:", "about:", "filesystem:"])

function safeRedirect(raw: string) {
  const u = URL.parse(raw)
  if (!u || blockedSchemes.has(u.protocol)) return false
  if (u.protocol === "http:") return ["localhost", "127.0.0.1", "[::1]"].includes(u.hostname)
  return true
}
