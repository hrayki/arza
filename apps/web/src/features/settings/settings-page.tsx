import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { formatDistanceToNow } from "date-fns"
import { Check, ChevronRight, Copy, Laptop, RefreshCw, UserRound, Waypoints, type LucideIcon } from "lucide-react"
import { useEffect, useRef, useState, type ReactNode } from "react"
import { confirmAction } from "@/components/confirm"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/hooks"
import { BackLink, Page, PageHeader, TopBar } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { useNavigate, useSearch } from "@tanstack/react-router"
import { useIsMobile } from "@/lib/use-mobile"
import { listHeading, listRow, listRowOn, Mark } from "@/components/rail"
import { cn } from "@/lib/utils"
import { AccountSettings } from "./account-settings"
import { DevicesSettings } from "./devices-settings"
import { UpdateSettings } from "./update-settings"

const mcpUrl = `${window.location.origin}/mcp`

function ConnectAI() {
  const qc = useQueryClient()
  const { data: tokens = [] } = useQuery({
    queryKey: keys.tokens,
    queryFn: async () => (await unwrap(api.GET("/api/v1/account/tokens"))) ?? [],
  })
  const [name, setName] = useState("token")
  const [write, setWrite] = useState(true)
  const [created, setCreated] = useState<{ name: string; token: string } | null>(null)

  const create = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/tokens", { body: { name: name.trim(), scope: write ? "write" : "read" } })),
    onSuccess: (res) => {
      setCreated({ name: res.item.name, token: res.token })
      qc.invalidateQueries({ queryKey: keys.tokens })
    },
  })
  const revoke = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/account/tokens/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.tokens }),
  })
  const { data: apps = [] } = useQuery({
    queryKey: ["oauth-grants"],
    queryFn: async () => (await unwrap(api.GET("/api/v1/account/oauth-grants"))) ?? [],
  })
  const signOut = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/account/oauth-grants/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["oauth-grants"] }),
  })

  return (
    <div>
      <div>
        <section className="rounded-xl border p-5">
          <h2 className="text-sm font-semibold">Connect with sign-in</h2>
          <div className="mt-1 space-y-0.5 text-sm text-muted-foreground">
            <p>In Claude: Settings → Connectors → Add custom connector.</p>
            <p>In ChatGPT: Settings → Apps → Developer mode → Create.</p>
            <p>Paste this address and sign in to Arza when asked.</p>
          </div>
          <div className="mt-3">
            <CopyBlock label="Address" value={mcpUrl} />
          </div>
          {apps.length > 0 && (
            <div className="mt-4 divide-y rounded-xl border">
              {apps.map((g) => (
                <div key={g.id} className="flex items-center gap-3 px-4 py-3 text-sm">
                  <div className="flex-1">
                    <div className="font-medium">{g.client_name}</div>
                    <div className="text-xs text-muted-foreground">
                      {g.scope === "write" ? "Read & write" : "Read only"} · signed in{" "}
                      {formatDistanceToNow(new Date(g.created_at), { addSuffix: true })}
                      {g.last_used_at && ` · active ${formatDistanceToNow(new Date(g.last_used_at), { addSuffix: true })}`}
                    </div>
                  </div>
                  <Button variant="ghost" size="sm" disabled={signOut.isPending} onClick={() => signOut.mutate(g.id)}>
                    Sign out
                  </Button>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="mt-8 rounded-xl border p-5">
          <h2 className="text-sm font-semibold">New token</h2>
          <div className="mt-4 flex flex-wrap items-end gap-4">
            <div className="flex flex-1 flex-col gap-1.5">
              <Label htmlFor="token-name">Name</Label>
              <Input id="token-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="token" />
            </div>
            <div className="flex h-9 items-center gap-2">
              <Switch id="token-write" checked={write} onCheckedChange={setWrite} />
              <Label htmlFor="token-write" className="font-normal">
                Can make changes
              </Label>
            </div>
            <Button onClick={() => create.mutate()} disabled={!name.trim() || create.isPending}>
              Create token
            </Button>
          </div>

          {created && (
            <div className="mt-5 space-y-3 rounded-xl bg-muted p-4 text-sm">
              <p>
                Token for <b>{created.name}</b>. It is shown only once.
              </p>
              <CopyBlock label="Token" value={created.token} />
              <CopyBlock
                label="Generic MCP config"
                value={JSON.stringify(
                  { mcpServers: { arza: { type: "http", url: mcpUrl, headers: { Authorization: `Bearer ${created.token}` } } } },
                  null,
                  2,
                )}
              />
            </div>
          )}
        </section>

        <section className="mt-8">
          <h2 className="text-sm font-semibold">Active tokens</h2>
          <div className="mt-3 divide-y rounded-xl border">
            {tokens.length === 0 && <p className="p-4 text-sm text-muted-foreground">No tokens yet.</p>}
            {tokens.map((t) => (
              <div key={t.id} className="flex items-center gap-3 px-4 py-3 text-sm">
                <div className="flex-1">
                  <div className="font-medium">{t.name}</div>
                  <div className="text-xs text-muted-foreground">
                    {t.scope === "write" ? "Read & write" : "Read only"} · created{" "}
                    {formatDistanceToNow(new Date(t.created_at), { addSuffix: true })} ·{" "}
                    {t.last_used_at ? `used ${formatDistanceToNow(new Date(t.last_used_at), { addSuffix: true })}` : "never used"}
                  </div>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  className="text-destructive hover:text-destructive"
                  onClick={() =>
                    confirmAction(`Revoke “${t.name}”?`, {
                      body: "Clients using it stop working.",
                      action: "Revoke",
                      destructive: true,
                    }).then((ok) => ok && revoke.mutate(t.id))
                  }
                >
                  Revoke
                </Button>
              </div>
            ))}
          </div>
        </section>
      </div>
    </div>
  )
}

export function CopyBlock({ label, value }: { label: string; value: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <div>
      <div className="mb-1 text-xs text-muted-foreground">{label}</div>
      <div className="relative">
        <pre className="overflow-x-auto rounded-md border bg-background p-2.5 pr-10 font-mono text-xs whitespace-pre-wrap break-all">
          {value}
        </pre>
        <button
          className="absolute top-1.5 right-1.5 rounded-[3px] p-1 hover:bg-accent"
          onClick={() => {
            navigator.clipboard.writeText(value)
            setCopied(true)
            setTimeout(() => setCopied(false), 1500)
          }}
          aria-label={`Copy ${label}`}
        >
          {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
        </button>
      </div>
    </div>
  )
}

export type SettingsTab = "account" | "devices" | "ai" | "updates"

type SettingsSection = { id: SettingsTab; label: string; icon: LucideIcon; wide?: boolean }

export function SettingsPage() {
  const { tab } = useSearch({ from: "/app/settings" })
  const navigate = useNavigate({ from: "/settings" })
  const mobile = useIsMobile()
  const groups: { label: string; items: SettingsSection[] }[] = [
    {
      label: "Connections",
      items: [
        { id: "ai", label: "Connect your AI", icon: Waypoints },
        { id: "devices", label: "Devices", icon: Laptop },
      ],
    },
    {
      label: "You",
      items: [{ id: "account", label: "Account", icon: UserRound }],
    },
    {
      label: "Server",
      items: [{ id: "updates", label: "Updates", icon: RefreshCw }],
    },
  ]
  const all = groups.flatMap((g) => g.items)
  const current = all.find((t) => t.id === tab) ?? (mobile ? undefined : all[0])
  const open = (id: SettingsTab) => navigate({ search: { tab: id } })
  const [find, setFind] = useState("")

  if (mobile && !current) {
    return (
      <Page>
        <PageHeader title="Settings" />
        <Input
          value={find}
          onChange={(e) => setFind(e.target.value)}
          placeholder="Find a setting…"
          className="mb-5"
          aria-label="Find a setting"
        />
        <div className="space-y-6">
          {groups
            .map((g) => ({ ...g, items: g.items.filter((t) => matches(t, find)) }))
            .filter((g) => g.items.length)
            .map((g) => (
              <div key={g.label}>
                <div className="mb-1.5 px-1 text-xs font-medium text-muted-foreground">{g.label}</div>
                <div className="divide-y overflow-hidden rounded-xl border bg-card">
                  {g.items.map((t) => (
                    <button
                      key={t.id}
                      onClick={() => open(t.id)}
                      className="flex h-12 w-full items-center gap-3 px-4 text-left text-[15px] active:bg-accent"
                    >
                      <t.icon className="size-4.5 text-muted-foreground" />
                      {t.label}
                      <ChevronRight className="ml-auto size-4 text-muted-foreground/60" />
                    </button>
                  ))}
                </div>
              </div>
            ))}
        </div>
      </Page>
    )
  }

  const section = current ?? all[0]!
  const render = (id: SettingsTab) =>
    id === "ai" ? <ConnectAI /> : id === "devices" ? <DevicesSettings /> : id === "updates" ? <UpdateSettings /> : <AccountSettings />
  const content = render(section.id)

  if (mobile) {
    return (
      <Page bar={<TopBar back={<BackLink to="/settings" label="Settings" />} />}>
        <PageHeader title={section.label} />
        {content}
      </Page>
    )
  }

  return <OnePage groups={groups} start={tab} render={render} onSeen={(id) => navigate({ search: { tab: id }, replace: true })} />
}

// Words a person might look for, by the section that holds them.
const holds: Partial<Record<SettingsTab, string>> = {
  account: "username password two-factor 2fa theme light dark time zone reminders import export download",
  devices: "devices computer desktop browser pair tray",
  ai: "mcp claude chatgpt codex cursor token connect api",
  updates: "update version release server",
}

function matches(t: SettingsSection, q: string) {
  const words = q.trim().toLowerCase().split(/\s+/).filter(Boolean)
  const text = `${t.label} ${holds[t.id] ?? ""}`.toLowerCase()
  return words.every((w) => text.includes(w))
}

// Settings on a wide screen: every section on one page, its contents beside it, and a box that finds a setting by
// what it's called. A section's own content is fetched when it's first scrolled near, not all at once.
function OnePage({
  groups,
  start,
  render,
  onSeen,
}: {
  groups: { label: string; items: SettingsSection[] }[]
  start?: SettingsTab
  render: (id: SettingsTab) => ReactNode
  onSeen: (id: SettingsTab) => void
}) {
  const all = groups.flatMap((g) => g.items)
  const pane = useRef<HTMLDivElement>(null)
  const [find, setFind] = useState("")
  const [at, setAt] = useState<SettingsTab>(start && all.some((t) => t.id === start) ? start : all[0]!.id)
  const [shown, setShown] = useState<Set<SettingsTab>>(() => new Set([at]))
  // Sections above the one gone to grow as their content arrives: it is held at the top until they settle or the
  // person scrolls.
  const held = useRef<SettingsTab | null>(null)
  const found = groups.map((g) => ({ ...g, items: g.items.filter((t) => matches(t, find)) })).filter((g) => g.items.length)
  const visible = found.flatMap((g) => g.items)
  const listed = visible.map((t) => t.id).join(" ")
  const put = (id: SettingsTab) => pane.current?.querySelector(`[data-section="${id}"]`)?.scrollIntoView({ block: "start" })
  const go = (id: SettingsTab) => {
    setShown((s) => new Set(s).add(id))
    held.current = id
    setAt(id)
    requestAnimationFrame(() => put(id))
    window.setTimeout(() => held.current === id && (held.current = null), 2500)
  }
  useEffect(() => {
    const root = pane.current
    const inner = root?.firstElementChild
    if (!root || !inner) return
    const settle = new ResizeObserver(() => held.current && put(held.current))
    settle.observe(inner)
    const let_go = () => (held.current = null)
    root.addEventListener("wheel", let_go, { passive: true })
    root.addEventListener("touchmove", let_go, { passive: true })
    return () => {
      settle.disconnect()
      root.removeEventListener("wheel", let_go)
      root.removeEventListener("touchmove", let_go)
    }
  }, [])
  useEffect(() => {
    if (start && start !== all[0]!.id) go(start)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  useEffect(() => {
    const root = pane.current
    if (!root) return
    const near = new IntersectionObserver(
      (entries) => {
        const ids = entries.filter((e) => e.isIntersecting).map((e) => (e.target as HTMLElement).dataset.section as SettingsTab)
        if (ids.length) setShown((s) => (ids.every((id) => s.has(id)) ? s : new Set([...s, ...ids])))
      },
      { root, rootMargin: "400px 0px" },
    )
    const top = new IntersectionObserver(
      (entries) => {
        const e = entries.filter((x) => x.isIntersecting).sort((x, y) => x.boundingClientRect.top - y.boundingClientRect.top)[0]
        if (e && !held.current) setAt((e.target as HTMLElement).dataset.section as SettingsTab)
      },
      { root, rootMargin: "0px 0px -70% 0px" },
    )
    for (const el of root.querySelectorAll("[data-section]")) {
      near.observe(el)
      top.observe(el)
    }
    return () => {
      near.disconnect()
      top.disconnect()
    }
  }, [listed])
  useEffect(() => {
    onSeen(at)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [at])
  return (
    <div className="flex h-full">
      <nav className="w-60 shrink-0 overflow-y-auto border-r px-3 pt-5 pb-8" aria-label="Settings">
        <div className="px-1">
          <PageHeader title="Settings" className="mb-3" />
        </div>
        <div className="px-1">
          <Input
            value={find}
            onChange={(e) => {
              setFind(e.target.value)
              pane.current?.scrollTo({ top: 0 })
            }}
            onKeyDown={(e) => e.key === "Enter" && found[0]?.items[0] && go(found[0].items[0].id)}
            placeholder="Find a setting…"
            aria-label="Find a setting"
            className="h-8"
          />
        </div>
        {found.length === 0 && <p className="mt-4 px-2 text-[13px] text-muted-foreground">Nothing by that name.</p>}
        {found.map((g) => (
          <div key={g.label} className="mt-3.5">
            <h2 className={listHeading}>{g.label}</h2>
            {g.items.map((t) => (
              <button
                key={t.id}
                onClick={() => go(t.id)}
                aria-current={t.id === at ? "true" : undefined}
                className={cn(listRow, t.id === at && listRowOn)}
              >
                <Mark>
                  <t.icon className="size-4" strokeWidth={1.7} />
                </Mark>
                {t.label}
              </button>
            ))}
          </div>
        ))}
      </nav>
      <div ref={pane} className="min-w-0 flex-1 overflow-y-auto">
        <div className="max-w-4xl px-10 pt-5 pb-24">
          {visible.map((t) => (
            <section key={t.id} data-section={t.id} className="scroll-mt-5 pb-12">
              <PageHeader level={2} title={t.label} />
              {shown.has(t.id) ? render(t.id) : <div className="h-40" />}
            </section>
          ))}
        </div>
      </div>
    </div>
  )
}
