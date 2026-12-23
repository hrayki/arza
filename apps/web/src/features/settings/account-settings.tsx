import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Laptop, Smartphone } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { encode } from "uqr"
import { api, unwrap } from "@/api/client"
import { meQuery } from "@/api/hooks"
import { keys } from "@/api/keys"
import { confirmAction } from "@/components/confirm"
import { leave } from "@/components/sign-out"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Password } from "@/components/ui/password"
import { momentInWords } from "@/lib/dates"
import { counted } from "@/lib/utils"
import { Part, Row, Side } from "./row"

export function Account() {
  const qc = useQueryClient()
  const { data: me } = useQuery(meQuery)
  return (
    <Part id="you">
      <Row
        id="username"
        detail={me?.username}
        action={
          <Button size="sm" variant="outline" onClick={() => void leave(qc)}>
            Sign out
          </Button>
        }
      />
      <Row id="password" label="Password" action={<ChangePassword />} />
      <TwoFactor />
      <Devices />
    </Part>
  )
}

function deviceName(ua: string) {
  if (!ua) return "Unknown device"
  if (/^Arza Android/i.test(ua)) return "Arza for Android"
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

const few = 4

function Devices() {
  const qc = useQueryClient()
  const { data } = useQuery({
    queryKey: keys.sessions,
    queryFn: () => unwrap(api.GET("/api/v1/account/sessions")),
  })
  const refresh = () => qc.invalidateQueries({ queryKey: keys.sessions })
  const revoke = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/account/sessions/{id}", { params: { path: { id } } })),
    onSettled: refresh,
  })
  const revokeOthers = useMutation({
    mutationFn: () => unwrap(api.DELETE("/api/v1/account/sessions")),
    onSuccess: () => toast.success("Signed out everywhere else"),
    onSettled: refresh,
  })
  const sessions = [...(data ?? [])].sort((a, b) => Number(b.current) - Number(a.current))
  const others = sessions.some((s) => !s.current)
  const [all, setAll] = useState(false)
  const shown = all ? sessions : sessions.slice(0, few)

  return (
    <Row
      id="devices"
      action={
        others && (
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
      <ul className="space-y-1">
        {shown.map((s) => {
          const name = deviceName(s.user_agent)
          const Icon = /Android|iOS/.test(name) ? Smartphone : Laptop
          return (
            <li key={s.id} className="flex items-center gap-3">
              <Icon className="size-4 shrink-0 text-muted-foreground" strokeWidth={1.7} />
              <div className="min-w-0 flex-1">
                <Side
                  action={
                    !s.current && (
                      <Button
                        variant="ghost"
                        size="sm"
                        className="-mr-2.5"
                        disabled={revoke.isPending}
                        aria-label={`Sign out ${name}`}
                        onClick={() =>
                          confirmAction(`Sign out ${name}?`, { action: "Sign out", destructive: true }).then(
                            (ok) => ok && revoke.mutate(s.id),
                          )
                        }
                      >
                        Sign out
                      </Button>
                    )
                  }
                >
                  <span className="text-sm">{name}</span>
                  <span className="ml-2 text-[13px] text-muted-foreground tabular-nums">
                    {s.current ? "This browser" : momentInWords(s.last_seen_at)}
                  </span>
                </Side>
              </div>
            </li>
          )
        })}
      </ul>
      {sessions.length > shown.length && (
        <Button variant="ghost" size="sm" className="mt-1 -ml-2.5 text-muted-foreground" onClick={() => setAll(true)}>
          Show {counted(sessions.length - shown.length)} more
        </Button>
      )}
    </Row>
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
        <Button size="sm" variant="outline">
          Change password
        </Button>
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
            <Password id="current-password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="new-password">New password</Label>
            <Password
              id="new-password"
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
      <Row
        id="two-factor"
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
            onClick={async () => {
              await navigator.clipboard.writeText(codes.join("\n"))
              toast.success("Copied")
            }}
          >
            Copy
          </Button>
          <Button onClick={() => setCodes(null)}>I've saved them</Button>
        </div>
      </Row>
    )
  }

  if (setup) {
    return (
      <Row id="two-factor" detail="Scan this with your authenticator app, then enter the code it shows.">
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
      </Row>
    )
  }

  if (!me?.two_factor) {
    return (
      <Row
        id="two-factor"
        detail="Off. Turned on, signing in also asks for a code from your phone."
        action={
          <Button size="sm" variant="outline" disabled={!me || start.isPending} onClick={() => start.mutate()}>
            Set up
          </Button>
        }
      />
    )
  }

  return (
    <Row
      id="two-factor"
      detail="On. Signing in also asks for a code from your phone."
      action={
        mode === null && (
          <Button size="sm" variant="outline" onClick={() => setMode("off")}>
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
            <Password id="tf-password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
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
    </Row>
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
