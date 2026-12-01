import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { formatDistanceToNow } from "date-fns"
import { BadgeCheck } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { encode } from "uqr"
import { api, unwrap } from "@/api/client"
import { keys, meQuery } from "@/api/hooks"
import { confirmAction } from "@/components/confirm"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { SegmentedControl, Select } from "@/components/ui/select"
import { setTheme, themeChoices, useTheme } from "@/lib/theme"
import { deviceTimeZone, useSetTimeZone, useSettings } from "@/lib/time-zone"
import { cn } from "@/lib/utils"
import { ImportExport } from "./import-settings"

export function AccountSettings() {
  return (
    <div className="space-y-8">
      <Profile />
      <Sessions />
      <Preferences />
      <ImportExport />
    </div>
  )
}

/** One setting on a line of a card: what it is (and its state) on the left, its buttons on the right, anything it opens
 * underneath. */
export function Line({
  label,
  detail,
  action,
  first,
  children,
}: {
  label: string
  detail?: React.ReactNode
  action?: React.ReactNode
  first?: boolean
  children?: React.ReactNode
}) {
  return (
    <div className={cn(!first && "mt-4 border-t pt-4")}>
      <div className="flex items-center justify-between gap-4 text-sm">
        <div className="min-w-0">
          <div>{label}</div>
          {detail && <div className="mt-0.5 text-xs text-muted-foreground">{detail}</div>}
        </div>
        {action && <div className="flex shrink-0 items-center gap-2">{action}</div>}
      </div>
      {children && <div className="mt-4">{children}</div>}
    </div>
  )
}

export function Section({
  title,
  description,
  action,
  children,
}: {
  title: string
  description?: string
  action?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <section className="rounded-xl border p-5">
      <div className="flex items-center justify-between gap-4">
        <h2 className="text-sm font-semibold">{title}</h2>
        {action}
      </div>
      {description && <p className="mt-1 text-sm text-muted-foreground">{description}</p>}
      <div className="mt-4">{children}</div>
    </section>
  )
}

function Profile() {
  const { data: me } = useQuery(meQuery)

  return (
    <Section title="Profile">
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="flex flex-col gap-1.5">
          <Label>Username</Label>
          <div className="flex h-9 items-center gap-2 rounded-md border bg-muted/40 px-3 text-sm">
            <span className="truncate">{me?.username}</span>
          </div>
        </div>
      </div>
      <Line label="Password" action={<ChangePassword />} />
      <TwoFactor />
    </Section>
  )
}

function deviceName(ua: string) {
  if (!ua) return "Unknown device"
  if (/^Arza Android/i.test(ua)) return "Arza for Android"
  if (/^arza-tray/i.test(ua)) return "Arza tray"
  const browser = /Edg\//.test(ua)
    ? "Edge"
    : /Firefox\//.test(ua)
      ? "Firefox"
      : /Chrome\//.test(ua)
        ? "Chrome"
        : /Safari\//.test(ua)
          ? "Safari"
          : null
  const os = /Android/.test(ua)
    ? "Android"
    : /iPhone|iPad/.test(ua)
      ? "iOS"
      : /Mac OS X/.test(ua)
        ? "macOS"
        : /Windows/.test(ua)
          ? "Windows"
          : /Linux/.test(ua)
            ? "Linux"
            : null
  if (browser && os) return `${browser} on ${os}`
  return browser ?? os ?? ua.slice(0, 60)
}

function Sessions() {
  const qc = useQueryClient()
  const { data } = useQuery({
    queryKey: ["account", "sessions"],
    queryFn: () => unwrap(api.GET("/api/v1/account/sessions")),
  })
  const refresh = () => qc.invalidateQueries({ queryKey: ["account", "sessions"] })
  const revoke = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/account/sessions/{id}", { params: { path: { id } } })),
    onSettled: refresh,
  })
  const revokeOthers = useMutation({
    mutationFn: () => unwrap(api.DELETE("/api/v1/account/sessions")),
    onSuccess: () => toast.success("Signed out everywhere else"),
    onSettled: refresh,
  })
  const sessions = data ?? []
  const others = sessions.filter((s) => !s.current)

  return (
    <Section
      title="Signed in"
      action={
        others.length > 0 && (
          <Button
            variant="outline"
            size="sm"
            disabled={revokeOthers.isPending}
            onClick={() =>
              confirmAction("Sign out everywhere else?", {
                body: "Every other browser and phone has to sign in again.",
                action: "Sign out",
                destructive: true,
              }).then((ok) => ok && revokeOthers.mutate())
            }
          >
            Sign out everywhere else
          </Button>
        )
      }
    >
      {sessions.map((s, i) => (
        <Line
          key={s.id}
          first={i === 0}
          label={deviceName(s.user_agent)}
          detail={s.current ? "This browser" : `Active ${formatDistanceToNow(new Date(s.last_seen_at), { addSuffix: true })}`}
          action={
            !s.current && (
              <Button
                variant="ghost"
                size="sm"
                disabled={revoke.isPending}
                onClick={() =>
                  confirmAction(`Sign out ${deviceName(s.user_agent)}?`, { action: "Sign out", destructive: true }).then(
                    (ok) => ok && revoke.mutate(s.id),
                  )
                }
              >
                Sign out
              </Button>
            )
          }
        />
      ))}
    </Section>
  )
}

function Preferences() {
  const { preference } = useTheme()
  return (
    <Section title="Preferences">
      <Line first label="Theme" action={<SegmentedControl value={preference} onChange={setTheme} options={themeChoices} size="sm" />} />
      <TimeZone />
    </Section>
  )
}

const zones = (() => {
  const all = typeof Intl.supportedValuesOf === "function" ? Intl.supportedValuesOf("timeZone") : []
  return [...new Set(["UTC", ...all, deviceTimeZone])].filter(Boolean)
})()

const zoneName = (z: string) => z.replace(/_/g, " ").replace(/\//g, " / ")

function TimeZone() {
  const { data } = useSettings()
  const set = useSetTimeZone()
  const zone = typeof data?.time_zone === "string" ? data.time_zone : ""
  return (
    <Line
      label="Time zone"
      detail={
        zone && zone !== deviceTimeZone ? (
          <>
            Tasks remind you at their time here. This device is in {zoneName(deviceTimeZone)}.{" "}
            <button className="text-foreground underline underline-offset-2" onClick={() => set.mutate(deviceTimeZone)}>
              Use it
            </button>
          </>
        ) : (
          "Tasks remind you at their time here."
        )
      }
      action={
        <Select
          key={zone ? "set" : "unset"}
          value={zone}
          onChange={(z) => z && set.mutate(z)}
          options={zones.map((z) => ({ value: z, label: zoneName(z) }))}
          placeholder="Not set"
          size="sm"
          align="end"
          className="max-w-56"
          aria-label="Time zone"
        />
      }
    />
  )
}

function ChangePassword() {
  const [open, setOpen] = useState(false)
  const [current, setCurrent] = useState("")
  const [next, setNext] = useState("")
  const change = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/password", { body: { current_password: current, new_password: next } })),
    onSuccess: () => {
      setCurrent("")
      setNext("")
      setOpen(false)
      toast.success("Password changed")
    },
  })

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o)
        if (!o) {
          setCurrent("")
          setNext("")
        }
      }}
    >
      <DialogTrigger asChild>
        <Button variant="outline">Change password…</Button>
      </DialogTrigger>
      <DialogContent className="max-w-sm" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>Change password</DialogTitle>
        </DialogHeader>
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            change.mutate()
          }}
        >
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="current-password">Current password</Label>
            <Input
              id="current-password"
              type="password"
              autoComplete="current-password"
              value={current}
              onChange={(e) => setCurrent(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="new-password">New password</Label>
            <Input
              id="new-password"
              type="password"
              autoComplete="new-password"
              minLength={8}
              required
              value={next}
              onChange={(e) => setNext(e.target.value)}
            />
          </div>
          <Button type="submit" disabled={change.isPending || !next || !current} className="self-end">
            Change password
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function TwoFactor() {
  const qc = useQueryClient()
  const { data: me } = useQuery(meQuery)
  const [setup, setSetup] = useState<{ secret: string; uri: string } | null>(null)
  const [codes, setCodes] = useState<string[] | null>(null)
  const [code, setCode] = useState("")
  const [password, setPassword] = useState("")
  const [mode, setMode] = useState<"off" | null>(null)
  const done = () => {
    setCode("")
    setPassword("")
    setMode(null)
    qc.invalidateQueries({ queryKey: keys.me })
  }

  const start = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/totp/setup")),
    onSuccess: setSetup,
  })
  const enable = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/totp/enable", { body: { code } })),
    onSuccess: (r) => {
      setSetup(null)
      setCodes(r.recovery_codes ?? [])
      done()
    },
  })
  const disable = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/account/totp/disable", { body: { password } })),
    onSuccess: () => {
      toast.success("Two-factor sign-in is off")
      done()
    },
  })

  if (codes) {
    return (
      <Line
        label="Two-factor sign-in"
        detail="Save these recovery codes somewhere safe. Each works once, in place of a code, if you lose your phone. They won't be shown again."
      >
        <div className="grid grid-cols-2 gap-x-6 gap-y-1 rounded-md border bg-muted/40 p-4 font-mono text-sm sm:grid-cols-5">
          {codes.map((c) => (
            <span key={c}>{c}</span>
          ))}
        </div>
        <div className="mt-4 flex gap-2">
          <Button
            variant="outline"
            onClick={() => {
              navigator.clipboard.writeText(codes.join("\n"))
              toast.success("Copied")
            }}
          >
            Copy
          </Button>
          <Button onClick={() => setCodes(null)}>I've saved them</Button>
        </div>
      </Line>
    )
  }

  if (setup) {
    return (
      <Line label="Two-factor sign-in" detail="Scan this with your authenticator app, then enter the code it shows.">
        <div className="flex flex-col gap-5 sm:flex-row sm:items-start">
          <QRCode value={setup.uri} />
          <form
            className="flex flex-1 flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              enable.mutate()
            }}
          >
            <div className="text-xs text-muted-foreground">
              Can't scan? Enter this key instead:
              <code className="mt-1 block break-all rounded-[3px] bg-muted px-2 py-1 font-mono text-foreground">{setup.secret}</code>
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="totp-code">Code from the app</Label>
              <Input
                id="totp-code"
                autoComplete="one-time-code"
                inputMode="numeric"
                placeholder="123456"
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </div>
            <div className="flex gap-2">
              <Button type="submit" disabled={enable.isPending || !code}>
                Turn on
              </Button>
              <Button type="button" variant="ghost" onClick={() => setSetup(null)}>
                Cancel
              </Button>
            </div>
          </form>
        </div>
      </Line>
    )
  }

  if (!me?.two_factor) {
    return (
      <Line
        label="Two-factor sign-in"
        detail="Off"
        action={
          <Button variant="outline" disabled={!me || start.isPending} onClick={() => start.mutate()}>
            Set up
          </Button>
        }
      />
    )
  }

  return (
    <Line
      label="Two-factor sign-in"
      detail={
        <span className="flex items-center gap-1.5">
          <BadgeCheck className="size-3.5 text-foreground" /> On
        </span>
      }
      action={
        mode === null && (
          <Button variant="outline" onClick={() => setMode("off")}>
            Turn off
          </Button>
        )
      }
    >
      {mode !== null && (
        <form
          className="grid gap-4 sm:grid-cols-[1fr_1fr_auto] sm:items-end"
          onSubmit={(e) => {
            e.preventDefault()
            disable.mutate()
          }}
        >
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="tf-password">Password</Label>
            <Input
              id="tf-password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </div>
          <div className="flex gap-2">
            <Button type="submit" variant="destructive" disabled={!password || disable.isPending}>
              Turn off
            </Button>
            <Button type="button" variant="ghost" onClick={() => setMode(null)}>
              Cancel
            </Button>
          </div>
        </form>
      )}
    </Line>
  )
}

function QRCode({ value }: { value: string }) {
  const { data, size } = encode(value, { border: 2 })
  let path = ""
  data.forEach((row, y) =>
    row.forEach((on, x) => {
      if (on) path += `M${x},${y}h1v1h-1z`
    }),
  )
  return (
    <svg
      viewBox={`0 0 ${size} ${size}`}
      className="size-44 shrink-0 rounded-md bg-white"
      shapeRendering="crispEdges"
      role="img"
      aria-label="QR code"
    >
      <path d={path} fill="#000" />
    </svg>
  )
}
