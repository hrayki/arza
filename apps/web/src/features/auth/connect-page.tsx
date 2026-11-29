import { useMutation, useQuery } from "@tanstack/react-query"
import { useState } from "react"
import { api, ApiError, unwrap } from "@/api/client"
import { Button } from "@/components/ui/button"
import { SegmentedControl } from "@/components/ui/select"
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
  const returnsTo = URL.parse(ask.redirect_uri)?.host ?? ask.redirect_uri
  const { data: client, error: unknown } = useQuery({
    queryKey: ["oauth-client", ask.client_id],
    queryFn: () => unwrap(api.GET("/api/v1/oauth/clients/{id}", { params: { path: { id: ask.client_id } } })),
    retry: false,
  })
  const [access, setAccess] = useState<"write" | "read" | null>(null)
  const level = access ?? (readOnly ? "read" : "write")
  const answer = useMutation({
    mutationFn: async () => {
      const res = await fetch("/oauth/authorize", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...ask, scope: level }),
      })
      const body = (await res.json().catch(() => null)) as { redirect?: string; error?: string } | null
      if (!res.ok || !body?.redirect) throw body?.error ? new Error(body.error) : new ApiError(res.status)
      return body.redirect
    },
    onSuccess: (redirect) => window.location.assign(redirect),
  })

  const error = answer.error ?? unknown
  if (error) {
    return (
      <AuthLayout title="This sign-in link doesn't work" footer={null}>
        <p className="text-center text-sm text-muted-foreground">
          {error instanceof Error ? error.message : "Try connecting again from the app."}
        </p>
      </AuthLayout>
    )
  }
  if (!client) return null
  return (
    <AuthLayout title={`Connect ${client.name} to Arza`} footer={`You can sign it out any time in Settings → Connect your AI.`}>
      <div className="flex flex-col gap-4 rounded-xl border bg-background p-5 text-sm">
        <p>
          <span className="font-medium">{client.name}</span> will be able to use your library through Arza's tools. You'll go back to{" "}
          <span className="font-medium">{returnsTo}</span>.
        </p>
        <SegmentedControl
          className="w-full"
          value={level}
          onChange={setAccess}
          options={[
            { value: "write", label: "Read and change" },
            { value: "read", label: "Read only" },
          ]}
        />
        <div className="flex gap-2">
          <Button className="flex-1" disabled={answer.isPending} onClick={() => answer.mutate()}>
            Allow
          </Button>
        </div>
      </div>
    </AuthLayout>
  )
}
