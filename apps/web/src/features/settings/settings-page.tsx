import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Copy, Download, Laptop, LogOut, Plus, Trash2 } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, unwrapList } from "@/api/client"
import { Card, Page, PageHeader } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { fmtRelative } from "@/lib/format"
import { cn } from "@/lib/utils"

const LEDGERS = [
  { key: "money", label: "Money" },
  { key: "food", label: "Food" },
  { key: "training", label: "Training & body" },
]

export function SettingsPage() {
  const qc = useQueryClient()
  const [curPw, setCurPw] = useState("")
  const [newPw, setNewPw] = useState("")
  const [computerName, setComputerName] = useState("")
  const [deviceToken, setDeviceToken] = useState("")

  const { data: settings } = useQuery({
    queryKey: ["settings"],
    queryFn: () => unwrap(api.GET("/api/v1/settings")),
  })

  const { data: devices = [] } = useQuery({
    queryKey: ["devices"],
    queryFn: () => unwrapList(api.GET("/api/v1/devices")),
  })

  const updateSetting = useMutation({
    mutationFn: ({ key, value }: { key: string; value: unknown }) => unwrap(api.PATCH("/api/v1/settings", { body: { key, value } })),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["settings"] })
      toast.success("Saved")
    },
  })

  const changePassword = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/password", { body: { current_password: curPw, new_password: newPw } })),
    onSuccess: () => {
      setCurPw("")
      setNewPw("")
      toast.success("Password updated")
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Could not change password"),
  })

  const pairDevice = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/devices", { body: { name: computerName.trim(), platform: "desktop" } })),
    onSuccess: (res) => {
      setDeviceToken(res.token)
      setComputerName("")
      void qc.invalidateQueries({ queryKey: ["devices"] })
    },
  })

  const removeDevice = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/devices/{id}", { params: { path: { id } } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["devices"] }),
  })

  const signOut = async () => {
    await api.POST("/api/v1/auth/logout")
    window.location.assign("/login")
  }

  const hiddenLedgers = (settings?.hidden_ledgers as string[] | undefined) ?? []
  const allowComputers = Boolean(settings?.allow_computers)

  const toggleLedger = (key: string, visible: boolean) => {
    const next = visible ? hiddenLedgers.filter((k) => k !== key) : [...new Set([...hiddenLedgers, key])]
    updateSetting.mutate({ key: "hidden_ledgers", value: next })
  }

  return (
    <Page>
      <PageHeader
        title="Settings"
        actions={
          <Button variant="outline" size="sm" onClick={signOut}>
            <LogOut className="size-4" />
            Sign out
          </Button>
        }
      />

      <div className="grid max-w-4xl gap-6">
        <Card title="Ledgers">
          <p className="mb-3 text-sm text-muted-foreground">Choose which ledger views appear in the sidebar.</p>
          <div className="space-y-3">
            {LEDGERS.map((l) => {
              const visible = !hiddenLedgers.includes(l.key)
              return (
                <div key={l.key} className="flex items-center justify-between">
                  <Label>{l.label}</Label>
                  <Switch checked={visible} onCheckedChange={(v) => toggleLedger(l.key, v)} />
                </div>
              )
            })}
          </div>
        </Card>

        <Card title="Computers">
          <div className="mb-4 flex items-center justify-between gap-4 border-b pb-4">
            <div>
              <p className="text-sm font-medium">Can use my computers</p>
              <p className="text-xs text-muted-foreground">
                Off by default. When enabled, connected AI clients can run commands and read/write files on paired tray computers.
              </p>
            </div>
            <Switch checked={allowComputers} onCheckedChange={(v) => updateSetting.mutate({ key: "allow_computers", value: v })} />
          </div>

          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (computerName.trim()) pairDevice.mutate()
            }}
            className="mb-4 flex gap-2"
          >
            <Input value={computerName} onChange={(e) => setComputerName(e.target.value)} placeholder="Computer name (e.g. ThinkPad)" />
            <Button type="submit" disabled={!computerName.trim() || pairDevice.isPending}>
              <Plus className="size-4" />
              Pair
            </Button>
          </form>

          {deviceToken && (
            <div className="mb-4 rounded-xl border bg-secondary p-3">
              <p className="text-xs font-medium">Run on that computer with the Arza tray service:</p>
              <div className="mt-1.5 flex items-center gap-2">
                <Input
                  readOnly
                  value={`arza-tray --server ${window.location.origin} --token ${deviceToken}`}
                  className="font-mono text-xs"
                />
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    void navigator.clipboard.writeText(`arza-tray --server ${window.location.origin} --token ${deviceToken}`)
                    toast.success("Copied")
                  }}
                >
                  <Copy className="size-3.5" />
                </Button>
              </div>
            </div>
          )}

          {devices.length === 0 ? (
            <p className="text-sm text-muted-foreground">No computers paired.</p>
          ) : (
            <div className="divide-y">
              {devices.map((d) => (
                <div key={d.id} className="flex items-center justify-between py-2.5 text-sm">
                  <div className="flex items-center gap-2.5">
                    <Laptop className={cn("size-4", d.online ? "text-earth" : "text-muted-foreground")} />
                    <div>
                      <p className="font-medium">{d.name}</p>
                      <p className="text-xs text-muted-foreground">{d.online ? "Online" : `Last seen ${fmtRelative(d.last_seen)}`}</p>
                    </div>
                  </div>
                  <Button variant="ghost" size="icon-xs" onClick={() => removeDevice.mutate(d.id)}>
                    <Trash2 className="size-3.5 text-destructive" />
                  </Button>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card title="Data & server">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="text-sm text-muted-foreground">
              <p>
                Version: <span className="font-medium text-foreground">{String(settings?.version ?? "dev")}</span>
              </p>
              <p>
                Storage: <span className="font-medium text-foreground">{String(settings?.storage_mode ?? "local")}</span>
              </p>
            </div>
            <a
              href="/api/v1/export"
              className="inline-flex h-9 items-center gap-2 rounded-md border bg-card px-3 text-sm font-medium hover:bg-accent"
            >
              <Download className="size-4" />
              Export zip
            </a>
          </div>
        </Card>

        <Card title="Change password">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              changePassword.mutate()
            }}
            className="grid max-w-sm gap-3"
          >
            <Input type="password" value={curPw} onChange={(e) => setCurPw(e.target.value)} placeholder="Current password" required />
            <Input
              type="password"
              minLength={8}
              value={newPw}
              onChange={(e) => setNewPw(e.target.value)}
              placeholder="New password"
              required
            />
            <Button type="submit" disabled={changePassword.isPending}>
              Update password
            </Button>
          </form>
        </Card>
      </div>
    </Page>
  )
}
