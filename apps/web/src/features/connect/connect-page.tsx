import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Copy, KeyRound, Trash2 } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, unwrapList } from "@/api/client"
import { Card, Page, PageHeader } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { fmtRelative } from "@/lib/format"

export function ConnectPage() {
  const qc = useQueryClient()
  const [name, setName] = useState("")
  const [createdToken, setCreatedToken] = useState("")

  const mcpUrl = `${window.location.origin}/mcp`

  const { data: tokens = [] } = useQuery({
    queryKey: ["tokens"],
    queryFn: () => unwrapList(api.GET("/api/v1/account/tokens")),
  })

  const { data: grants = [] } = useQuery({
    queryKey: ["oauth-grants"],
    queryFn: () => unwrapList(api.GET("/api/v1/account/oauth-grants")),
  })

  const createToken = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/tokens", { body: { name: name.trim(), scope: "write" } })),
    onSuccess: (res) => {
      setCreatedToken(res.token)
      setName("")
      void qc.invalidateQueries({ queryKey: ["tokens"] })
    },
  })

  const revokeToken = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/account/tokens/{id}", { params: { path: { id } } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["tokens"] }),
  })

  const revokeGrant = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/account/oauth-grants/{id}", { params: { path: { id } } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["oauth-grants"] }),
  })

  const copy = (text: string) => {
    void navigator.clipboard.writeText(text)
    toast.success("Copied")
  }

  return (
    <Page>
      <PageHeader
        title="Connect your AI"
        description="Point any MCP-compatible AI client (Claude, ChatGPT, Codex, Cursor) at your Arza server."
      />

      <Card title="MCP endpoint" className="mb-6">
        <div className="flex items-center gap-2">
          <Input readOnly value={mcpUrl} className="font-mono text-sm" />
          <Button variant="outline" onClick={() => copy(mcpUrl)}>
            <Copy className="size-4" />
            Copy
          </Button>
        </div>
        <p className="mt-2 text-xs text-muted-foreground">
          Clients that support MCP OAuth sign in through your browser automatically. For clients that use bearer tokens, create one below.
        </p>
      </Card>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card title="Connected OAuth apps">
          {grants.length === 0 ? (
            <p className="text-sm text-muted-foreground">No OAuth apps connected yet.</p>
          ) : (
            <div className="divide-y">
              {grants.map((g) => (
                <div key={g.id} className="flex items-center justify-between py-2.5 text-sm">
                  <div>
                    <p className="font-medium">{g.client_name}</p>
                    <p className="text-xs text-muted-foreground">
                      {g.scope} · {g.last_used_at ? `last used ${fmtRelative(g.last_used_at)}` : "never used"}
                    </p>
                  </div>
                  <Button variant="ghost" size="icon-xs" onClick={() => revokeGrant.mutate(g.id)}>
                    <Trash2 className="size-3.5 text-destructive" />
                  </Button>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card title="API tokens">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (name.trim()) createToken.mutate()
            }}
            className="mb-4 flex gap-2"
          >
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Token label (e.g. Claude Code)" />
            <Button type="submit" disabled={!name.trim() || createToken.isPending}>
              <KeyRound className="size-4" />
              Create
            </Button>
          </form>

          {createdToken && (
            <div className="mb-4 rounded-xl border bg-secondary p-3">
              <p className="text-xs font-medium">Copy this token now — it won't be shown again:</p>
              <div className="mt-1.5 flex items-center gap-2">
                <Input readOnly value={createdToken} className="font-mono text-xs" />
                <Button size="sm" variant="outline" onClick={() => copy(createdToken)}>
                  Copy
                </Button>
              </div>
            </div>
          )}

          <div className="divide-y">
            {tokens.map((t) => (
              <div key={t.id} className="flex items-center justify-between py-2.5 text-sm">
                <div>
                  <p className="font-medium">{t.name}</p>
                  <p className="text-xs text-muted-foreground">{t.scope}</p>
                </div>
                <Button variant="ghost" size="icon-xs" onClick={() => revokeToken.mutate(t.id)}>
                  <Trash2 className="size-3.5 text-destructive" />
                </Button>
              </div>
            ))}
          </div>
        </Card>
      </div>
    </Page>
  )
}
