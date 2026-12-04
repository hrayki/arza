import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { formatDistanceToNow } from "date-fns"
import { useState } from "react"
import { toast } from "sonner"
import { confirmAction } from "@/components/confirm"
import { api, unwrap } from "@/api/client"
import type { components } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { cn } from "@/lib/utils"
import { CopyBlock } from "./settings-page"

type Device = components["schemas"]["DeviceStatus"]

const devicesKey = ["devices"] as const
const settingsKey = ["settings"] as const

export function DevicesSettings() {
  const qc = useQueryClient()
  const { data: devices = [], isLoading } = useQuery({
    queryKey: devicesKey,
    queryFn: async () => (await unwrap(api.GET("/api/v1/devices"))) ?? [],
    refetchInterval: 30_000,
  })
  const { data: settings } = useQuery({ queryKey: settingsKey, queryFn: () => unwrap(api.GET("/api/v1/settings")) })
  const allowed = settings?.allow_computers === true
  const allow = useMutation({
    mutationFn: (on: boolean) => unwrap(api.PATCH("/api/v1/settings", { body: { key: "allow_computers", value: on } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: settingsKey }),
  })
  const [name, setName] = useState("")
  const [paired, setPaired] = useState<{ name: string; token: string } | null>(null)
  const pair = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/devices", { body: { name: name.trim() } })),
    onSuccess: (res) => {
      setPaired({ name: res.device.name, token: res.token })
      setName("")
      qc.invalidateQueries({ queryKey: devicesKey })
    },
  })

  return (
    <div className="space-y-8">
      <section>
        <div className="divide-y rounded-xl border">
          <Row
            title="Can use my computers"
            text="Let AI clients connected to Arza run commands and read and write files on your paired computers, while Arza's tray runs on them."
            checked={allowed}
            disabled={!settings || allow.isPending}
            onChange={(on) => allow.mutate(on)}
          />
          <form
            className="flex items-center gap-3 px-4 py-3"
            onSubmit={(e) => {
              e.preventDefault()
              pair.mutate()
            }}
          >
            <label htmlFor="pair-name" className="text-sm font-medium">
              Pair a computer
            </label>
            <Input
              id="pair-name"
              value={name}
              maxLength={60}
              placeholder="Its name in Arza"
              onChange={(e) => setName(e.target.value)}
              className="h-8 flex-1"
            />
            <Button size="sm" variant="outline" type="submit" disabled={!name.trim() || pair.isPending}>
              Pair
            </Button>
          </form>
          {paired && (
            <div className="space-y-3 px-4 py-3 text-sm">
              <p>
                On <b>{paired.name}</b>, run this and paste the token when it asks. The token is shown only once.
              </p>
              <CopyBlock label="Command" value={`arza-tray pair ${window.location.origin}`} />
              <CopyBlock label="Token" value={paired.token} />
              <p className="text-muted-foreground">
                Then <code className="font-mono text-xs">arza-tray install</code> keeps it running and starts it at every login.
              </p>
            </div>
          )}
        </div>
      </section>
      {devices.length > 0 ? (
        <section>
          <h2 className="text-sm font-semibold">Your computers and browsers</h2>
          <div className="mt-3 divide-y rounded-xl border">
            {devices.map((d) => (
              <DeviceRow key={d.id} device={d} allowed={allowed} />
            ))}
          </div>
        </section>
      ) : (
        !isLoading && (
          <p className="rounded-xl border px-4 py-6 text-center text-sm text-muted-foreground">
            Nothing yet. Pair a computer, then run the command it gives you there to start Arza's tray.
          </p>
        )
      )}
    </div>
  )
}

function DeviceRow({ device: d, allowed }: { device: Device; allowed: boolean }) {
  const qc = useQueryClient()
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE("/api/v1/devices/{id}", { params: { path: { id: d.id } } })),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: devicesKey })
      toast.success(`${d.name} removed`)
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Couldn't remove it"),
  })

  return (
    <div className="flex items-start gap-3 px-4 py-3 text-sm">
      <span
        className={cn("mt-1.5 size-2 shrink-0 rounded-full", d.online ? "bg-earth" : "bg-muted-foreground/40")}
        aria-label={d.online ? "online" : "offline"}
      />
      <div className="min-w-0 flex-1">
        <div className="font-medium">{d.name}</div>
        <div className="text-xs text-muted-foreground">
          {d.online
            ? "Online"
            : d.last_seen
              ? `Last seen ${formatDistanceToNow(new Date(d.last_seen), { addSuffix: true })}`
              : "Not connected yet"}
          {d.platform && ` · ${platformName(d.platform)}`}
        </div>
        <div className="mt-1.5 text-xs text-muted-foreground">
          {(d.platform === "browser"
            ? ["Arza can use this browser's tabs"]
            : [allowed ? "Arza can reach its files" : "No file access", allowed ? "Arza can run commands" : ""]
          )
            .filter(Boolean)
            .join(" · ")}
        </div>
      </div>
      <Button
        variant="ghost"
        size="sm"
        disabled={remove.isPending}
        onClick={() => {
          confirmAction(`Remove ${d.name}?`, {
            body:
              d.platform === "browser"
                ? "Arza stops using this browser, and the extension there disconnects."
                : "Arza stops reaching its files and commands, and the app there stops sharing them.",
            action: "Remove",
            destructive: true,
          }).then((ok) => ok && remove.mutate())
        }}
      >
        Remove
      </Button>
    </div>
  )
}

function platformName(p: string) {
  return { linux: "Linux", darwin: "macOS", windows: "Windows", win32: "Windows", browser: "Browser extension" }[p] ?? p
}

function Row({
  title,
  text,
  checked,
  disabled,
  onChange,
}: {
  title: string
  text: string
  checked: boolean
  disabled?: boolean
  onChange: (on: boolean) => void
}) {
  return (
    <div className="px-4 py-3">
      <label className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <div className="text-sm font-medium">{title}</div>
          <div className="text-xs text-muted-foreground">{text}</div>
        </div>
        <Switch checked={checked} disabled={disabled} onCheckedChange={onChange} />
      </label>
    </div>
  )
}
