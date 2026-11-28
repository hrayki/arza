import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Copy, Download, Laptop, LogOut, Plus, RefreshCw, ShieldCheck, Trash2, Upload } from "lucide-react"
import { useRef, useState } from "react"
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
  const [totpSetup, setTotpSetup] = useState<{ secret: string; uri: string } | null>(null)
  const [totpCode, setTotpCode] = useState("")
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([])
  const [disablePw, setDisablePw] = useState("")
  const [importing, setImporting] = useState(false)
  const [updating, setUpdating] = useState(false)
  const importInputRef = useRef<HTMLInputElement | null>(null)

  const { data: authStatus } = useQuery({
    queryKey: ["auth-status"],
    queryFn: () => unwrap(api.GET("/api/v1/auth/status")),
  })

  const { data: settings } = useQuery({
    queryKey: ["settings"],
    queryFn: () => unwrap(api.GET("/api/v1/settings")),
  })

  const {
    data: updateInfo,
    refetch: refetchUpdate,
    isFetching: checkingUpdate,
  } = useQuery({
    queryKey: ["system-update"],
    queryFn: () => unwrap(api.GET("/api/v1/system/update")),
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

  const startTotp = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/totp/setup")),
    onSuccess: (res) => {
      setTotpSetup(res)
      setTotpCode("")
      setRecoveryCodes([])
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Could not start 2FA setup"),
  })

  const enableTotp = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/totp/enable", { body: { code: totpCode.trim() } })),
    onSuccess: (res) => {
      setTotpSetup(null)
      setTotpCode("")
      setRecoveryCodes(res.recovery_codes ?? [])
      void qc.invalidateQueries({ queryKey: ["auth-status"] })
      toast.success("Two-factor authentication enabled")
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Invalid code"),
  })

  const disableTotp = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/totp/disable", { body: { password: disablePw } })),
    onSuccess: () => {
      setDisablePw("")
      setRecoveryCodes([])
      void qc.invalidateQueries({ queryKey: ["auth-status"] })
      toast.success("Two-factor authentication disabled")
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Could not disable 2FA"),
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

  const checkForUpdates = async () => {
    const res = await unwrap(api.GET("/api/v1/system/update", { params: { query: { refresh: true } } }))
    qc.setQueryData(["system-update"], res)
    if (res.check_error) {
      toast.error(res.check_error)
    } else if (res.update_available) {
      toast.success(`Update available: ${res.latest_version}`)
    } else {
      toast.success("Up to date")
    }
  }

  const applyUpdate = async () => {
    setUpdating(true)
    try {
      await unwrap(api.POST("/api/v1/system/update"))
      toast.info("Updating server and restarting...")
      const deadline = Date.now() + 90_000
      while (Date.now() < deadline) {
        await new Promise((r) => window.setTimeout(r, 2000))
        try {
          const res = await fetch("/healthz", { cache: "no-store" })
          if (res.ok) {
            window.location.reload()
            return
          }
        } catch {
          void 0
        }
      }
      setUpdating(false)
      void refetchUpdate()
      toast.error("Server did not come back within 90s; check container logs.")
    } catch (err) {
      setUpdating(false)
      toast.error(err instanceof Error ? err.message : "Could not start update")
    }
  }

  const importZip = async (file: File) => {
    setImporting(true)
    try {
      const res = await fetch("/api/v1/import", {
        method: "POST",
        headers: { "Content-Type": "application/zip" },
        body: file,
      })
      if (!res.ok) throw new Error(await res.text())
      const data = (await res.json()) as { imported?: number }
      toast.success(`Imported ${data.imported ?? 0} items`)
      void qc.invalidateQueries()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Import failed")
    } finally {
      setImporting(false)
      if (importInputRef.current) importInputRef.current.value = ""
    }
  }

  const signOut = async () => {
    await api.POST("/api/v1/auth/logout")
    window.location.assign("/login")
  }

  const hiddenLedgers = (settings?.hidden_ledgers as string[] | undefined) ?? []
  const allowComputers = Boolean(settings?.allow_computers)
  const twoFactorEnabled = Boolean(authStatus?.two_factor)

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
          <div className="flex flex-wrap items-center justify-between gap-4 border-b pb-4">
            <div className="space-y-1 text-sm text-muted-foreground">
              <p>
                Version: <span className="font-medium text-foreground">{String(settings?.version ?? "dev")}</span>
                {updateInfo?.latest_version && (
                  <span className="ml-2 text-xs">
                    (latest: <span className="font-medium text-foreground">{updateInfo.latest_version}</span>)
                  </span>
                )}
              </p>
              <p>
                Storage: <span className="font-medium text-foreground">{String(settings?.storage_mode ?? "local")}</span>
              </p>
              {updateInfo?.last_status?.status === "error" && (
                <p className="text-xs text-destructive">Last update failed: {updateInfo.last_status.error}</p>
              )}
              {updateInfo?.last_status?.status === "updated" && (
                <p className="text-xs text-earth">
                  Updated to {updateInfo.last_status.version} {fmtRelative(updateInfo.last_status.at)}
                </p>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button variant="outline" size="sm" onClick={() => void checkForUpdates()} disabled={checkingUpdate || updating}>
                <RefreshCw className={cn("size-4", checkingUpdate && "animate-spin")} />
                Check for updates
              </Button>
              {updateInfo?.update_available && updateInfo.managed && (
                <Button size="sm" onClick={() => void applyUpdate()} disabled={updating}>
                  {updating ? "Updating..." : `Update to ${updateInfo.latest_version}`}
                </Button>
              )}
            </div>
          </div>

          <div className="mt-4 flex flex-wrap items-center gap-2">
            <a
              href="/api/v1/export"
              className="inline-flex h-9 items-center gap-2 rounded-md border bg-card px-3 text-sm font-medium hover:bg-accent"
            >
              <Download className="size-4" />
              Export zip
            </a>
            <input
              ref={importInputRef}
              type="file"
              accept=".zip,application/zip"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0]
                if (f) void importZip(f)
              }}
            />
            <Button variant="outline" size="sm" onClick={() => importInputRef.current?.click()} disabled={importing}>
              <Upload className="size-4" />
              {importing ? "Importing..." : "Import zip"}
            </Button>
          </div>
        </Card>

        <Card title="Two-factor authentication">
          {twoFactorEnabled ? (
            <div className="space-y-3">
              <div className="flex items-center gap-2 text-sm text-earth">
                <ShieldCheck className="size-4" />
                Authenticator app is active.
              </div>
              {recoveryCodes.length > 0 && (
                <div className="rounded-xl border bg-secondary p-3">
                  <p className="text-xs font-medium">Save these recovery codes now — they are only shown once:</p>
                  <div className="mt-2 grid grid-cols-2 gap-1.5 font-mono text-xs">
                    {recoveryCodes.map((c) => (
                      <span key={c}>{c}</span>
                    ))}
                  </div>
                </div>
              )}
              <form
                onSubmit={(e) => {
                  e.preventDefault()
                  disableTotp.mutate()
                }}
                className="flex max-w-sm gap-2"
              >
                <Input
                  type="password"
                  value={disablePw}
                  onChange={(e) => setDisablePw(e.target.value)}
                  placeholder="Current password to disable"
                  required
                />
                <Button type="submit" variant="outline" disabled={disableTotp.isPending}>
                  Disable
                </Button>
              </form>
            </div>
          ) : totpSetup ? (
            <div className="space-y-3">
              <p className="text-sm text-muted-foreground">
                Add this secret to your authenticator app, then enter the 6-digit code to enable.
              </p>
              <div className="flex max-w-md items-center gap-2">
                <Input readOnly value={totpSetup.secret} className="font-mono text-xs" />
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    void navigator.clipboard.writeText(totpSetup.secret)
                    toast.success("Copied secret")
                  }}
                >
                  <Copy className="size-3.5" />
                </Button>
              </div>
              <form
                onSubmit={(e) => {
                  e.preventDefault()
                  enableTotp.mutate()
                }}
                className="flex max-w-sm gap-2"
              >
                <Input
                  value={totpCode}
                  onChange={(e) => setTotpCode(e.target.value)}
                  placeholder="6-digit code"
                  inputMode="numeric"
                  required
                />
                <Button type="submit" disabled={enableTotp.isPending}>
                  Enable
                </Button>
                <Button type="button" variant="ghost" onClick={() => setTotpSetup(null)}>
                  Cancel
                </Button>
              </form>
            </div>
          ) : (
            <div className="flex items-center justify-between gap-4">
              <p className="text-sm text-muted-foreground">Protect your account with an authenticator app (TOTP) and recovery codes.</p>
              <Button variant="outline" size="sm" onClick={() => startTotp.mutate()} disabled={startTotp.isPending}>
                Set up 2FA
              </Button>
            </div>
          )}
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
