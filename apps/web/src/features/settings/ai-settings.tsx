import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { useId, useState } from "react"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import type { Scope } from "@/api/schema"
import { confirmAction } from "@/components/confirm"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { fullDay, momentInWords } from "@/lib/dates"
import { CopyBox, Part, Row, Side } from "./row"

const address = `${window.location.origin}/mcp`

const steps = [
  ["Claude", "Settings → Connectors → Add custom connector"],
  ["ChatGPT", "Settings → Apps → Developer mode → Create"],
  ["Others", "Add a remote MCP server at this address"],
]

const mayDo = (scope: Scope) => (scope === "write" ? "Can read and change" : "Can only read")

const lastUsed = (at?: string) => (at ? `last used ${momentInWords(at)}` : "not used yet")

export function YourAI() {
  return (
    <Part id="ai">
      <Connect />
      <Tokens />
    </Part>
  )
}

function Connect() {
  const qc = useQueryClient()
  const { data: apps = [] } = useQuery({
    queryKey: keys.grants,
    queryFn: () => unwrap(api.GET("/api/v1/account/oauth-grants")),
  })
  const signOut = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/account/oauth-grants/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.grants }),
  })
  return (
    <Row
      id="connect"
      detail={
        <>
          Give the app this address. It sends you here to sign in, and you say if it may make changes. What it does shows in{" "}
          <Link to="/activity" search={{ show: "ai" }} className="text-foreground underline underline-offset-2">
            Recent activity
          </Link>
          , and can be undone there.
        </>
      }
    >
      <CopyBox label="Address" value={address} />
      <dl className="mt-3 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-[13px]">
        {steps.map(([app, where]) => (
          <div key={app} className="contents">
            <dt>{app}</dt>
            <dd className="text-muted-foreground">{where}</dd>
          </div>
        ))}
      </dl>
      {apps.length > 0 && (
        <ul className="mt-4 divide-y border-t">
          {apps.map((g) => (
            <li key={g.id} className="py-2.5 last:pb-0">
              <Side
                action={
                  <Button size="sm" variant="outline" disabled={signOut.isPending} onClick={() => signOut.mutate(g.id)}>
                    Sign out
                  </Button>
                }
              >
                <Named name={g.client_name} about={`${mayDo(g.scope)}, ${lastUsed(g.last_used_at)}`} />
              </Side>
            </li>
          ))}
        </ul>
      )}
    </Row>
  )
}

const Named = ({ name, about }: { name: string; about: string }) => (
  <>
    <div className="text-sm font-medium break-words">{name}</div>
    <div className="text-[13px] text-muted-foreground tabular-nums">{about}</div>
  </>
)

function Tokens() {
  const qc = useQueryClient()
  const { data: tokens = [] } = useQuery({
    queryKey: keys.tokens,
    queryFn: () => unwrap(api.GET("/api/v1/account/tokens")),
  })
  const [name, setName] = useState("")
  const [write, setWrite] = useState(true)
  const [created, setCreated] = useState<{ name: string; token: string } | null>(null)
  const change = useId()
  const create = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/tokens", { body: { name: name.trim(), scope: write ? "write" : "read" } })),
    onSuccess: (res) => {
      setCreated({ name: res.item.name, token: res.token })
      setName("")
      qc.invalidateQueries({ queryKey: keys.tokens })
    },
  })
  const revoke = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/account/tokens/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.tokens }),
  })
  return (
    <Row id="tokens" detail="For a script, or an app that can't send you here to sign in.">
      <form
        className="flex flex-wrap items-center gap-x-4 gap-y-3"
        onSubmit={(e) => {
          e.preventDefault()
          create.mutate()
        }}
      >
        <Input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="What it's for"
          aria-label="Name of the new token"
          className="h-8 min-w-40 flex-1 max-md:basis-full"
        />
        <label htmlFor={change} className="flex min-h-8 items-center gap-2 text-[13px] max-md:min-h-11">
          <Switch id={change} checked={write} onCheckedChange={setWrite} />
          Can make changes
        </label>
        <Button type="submit" size="sm" variant="outline" className="max-md:ml-auto" disabled={!name.trim() || create.isPending}>
          Create token
        </Button>
      </form>
      {created && (
        <div role="status" className="mt-4 space-y-3 rounded-xl bg-muted p-4 text-sm">
          <p>
            The token for <b className="font-medium">{created.name}</b>. Copy it now: it isn't shown again.
          </p>
          <CopyBox label="Token" value={created.token} />
          <p>Or as an MCP configuration:</p>
          <CopyBox
            label="MCP configuration"
            value={JSON.stringify(
              { mcpServers: { arza: { type: "http", url: address, headers: { Authorization: `Bearer ${created.token}` } } } },
              null,
              2,
            )}
          />
          <Button size="sm" variant="outline" onClick={() => setCreated(null)}>
            I've copied it
          </Button>
        </div>
      )}
      {tokens.length > 0 && (
        <ul className="mt-4 divide-y border-t">
          {tokens.map((t) => (
            <li key={t.id} className="py-2.5 last:pb-0">
              <Side
                action={
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      confirmAction(`Revoke “${t.name}”?`, {
                        body: "What uses it stops working.",
                        action: "Revoke",
                        destructive: true,
                      }).then((ok) => ok && revoke.mutate(t.id))
                    }
                  >
                    Revoke
                  </Button>
                }
              >
                <Named name={t.name} about={`${mayDo(t.scope)}, made ${fullDay(t.created_at)}, ${lastUsed(t.last_used_at)}`} />
              </Side>
            </li>
          ))}
        </ul>
      )}
    </Row>
  )
}
