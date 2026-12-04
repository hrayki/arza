import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowUpRight, Check, CircleArrowUp, RefreshCw } from "lucide-react"
import { useEffect, useRef, useState, useSyncExternalStore } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { Button } from "@/components/ui/button"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { cn } from "@/lib/utils"

export const updateKey = ["system-update"] as const

export const bare = (v?: string) => (v ?? "").trim().replace(/^v/, "")

export const named = (v: string) => (/^\d/.test(v.trim()) ? `v${v.trim()}` : v.trim())

let openWhenFound = false

const restartingListeners = new Set<() => void>()
let restartingFlag = false

export function setUpdateRestarting(next: boolean) {
  restartingFlag = next
  restartingListeners.forEach((f) => f())
}

export function useUpdateRestarting() {
  return useSyncExternalStore(
    (f) => {
      restartingListeners.add(f)
      return () => restartingListeners.delete(f)
    },
    () => restartingFlag,
  )
}

export async function backAfterRestart(from: string) {
  const deadline = Date.now() + 180_000
  let away = false
  while (Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 2000))
    try {
      const res = await fetch("/api/v1/system/update", { cache: "no-store" })
      if (!res.ok) {
        away = true
        continue
      }
      const info = (await res.json()) as { current_version?: string }
      if (away || info.current_version !== from) return true
    } catch {
      away = true
    }
  }
  return false
}

export function useUpdateInfo() {
  return useQuery({
    queryKey: updateKey,
    queryFn: () => unwrap(api.GET("/api/v1/system/update")),
    staleTime: 10 * 60_000,
    refetchInterval: 30 * 60_000,
  })
}

export function UpdateButton({
  className,
  as = "icon",
  align = "start",
  side = "top",
}: {
  className?: string
  as?: "icon" | "check" | "row"
  align?: "start" | "end"
  side?: "top" | "bottom" | "right"
}) {
  const qc = useQueryClient()
  const { data: info } = useUpdateInfo()
  const restarting = useUpdateRestarting()
  const [open, setOpen] = useState(false)
  const [current, setCurrent] = useState(false)
  const [error, setError] = useState("")
  const quiet = useRef<number | undefined>(undefined)

  useEffect(() => () => window.clearTimeout(quiet.current), [])

  const check = useMutation({
    mutationFn: () => unwrap(api.GET("/api/v1/system/update", { params: { query: { refresh: true } } })),
    onSuccess: (res) => {
      if (res.check_error) {
        toast.error(`Couldn't check for updates: ${res.check_error}`)
      } else if (res.update_available) {
        openWhenFound = true
      } else {
        setCurrent(true)
        toast.info("Arza is up to date.")
        window.clearTimeout(quiet.current)
        quiet.current = window.setTimeout(() => setCurrent(false), 3000)
      }
      qc.setQueryData(updateKey, res)
    },
    onError: (err) => {
      toast.error(`Couldn't check for updates: ${err instanceof Error ? err.message : String(err)}`)
    },
    meta: { quiet: true },
  })

  const trigger = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/system/update")),
    onSuccess: async () => {
      setError("")
      setUpdateRestarting(true)
      if (await backAfterRestart(info?.current_version ?? "")) {
        window.location.reload()
        return
      }
      setUpdateRestarting(false)
      qc.invalidateQueries({ queryKey: updateKey })
      const msg = "Arza hasn't come back yet. Reload the page in a minute."
      setError(msg)
      toast.error(msg)
    },
    onError: (err) => {
      const msg = err instanceof Error ? err.message : String(err)
      setError(msg)
      if (!open) toast.error(msg)
    },
    meta: { quiet: true },
  })

  const last = info?.last_status
  const busy = restarting || trigger.isPending || last?.status === "updating"
  const available = Boolean(info?.update_available && info.latest_version)
  const news = busy || available

  useEffect(() => {
    if (!available || as === "check" || !openWhenFound) return
    openWhenFound = false
    setError("")
    setOpen(true)
  }, [available, as])

  if (!info) return null

  if (!news) {
    if (!info.managed || as === "row") return null
    const label = check.isPending ? "Checking for updates" : current ? "Up to date" : "Check for updates"
    return (
      <button
        type="button"
        title={label}
        aria-label={label}
        aria-busy={check.isPending}
        disabled={check.isPending}
        onClick={() => check.mutate()}
        className={cn("disabled:cursor-default", className)}
      >
        {current ? (
          <Check className="size-4 text-earth" strokeWidth={1.7} />
        ) : (
          <RefreshCw className={cn("size-4", check.isPending && "animate-spin")} strokeWidth={1.7} />
        )}
      </button>
    )
  }
  if (as === "check") return null

  const target = info.latest_version ? named(info.latest_version) : "the latest version"
  const failed = !busy && last?.status === "error"
  const label = busy
    ? `Updating to ${target}…`
    : failed
      ? "The update didn't finish"
      : info.managed
        ? `Update to ${target}`
        : `${target} is out`
  const heading = busy ? "Updating" : failed ? "Update didn't finish" : "Update available"

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (next) setError("")
      }}
    >
      <PopoverTrigger asChild>
        {as === "row" ? (
          <button type="button" className={cn(className, "text-foreground")}>
            <span className="flex w-5 shrink-0 justify-center">
              <CircleArrowUp className={cn("size-4", busy && "animate-pulse")} strokeWidth={1.7} />
            </span>
            <span className="min-w-0 flex-1 truncate">{label}</span>
            {!busy && <span className="size-1.5 shrink-0 rounded-full bg-rubric" />}
          </button>
        ) : (
          <button type="button" title={label} aria-label={label} className={cn("relative", className)}>
            <CircleArrowUp className={cn("size-4", busy && "animate-pulse")} strokeWidth={1.7} />
            {!busy && <span className="absolute top-1.5 right-1.5 size-2 rounded-full bg-rubric ring-2 ring-background" />}
          </button>
        )}
      </PopoverTrigger>
      <PopoverContent align={align} side={side} className="w-80 p-4 max-md:w-[calc(100vw-1.5rem)]">
        <div className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">{heading}</div>
        <div className="mt-1.5 flex items-baseline gap-2">
          <span className="font-serif text-[18px] leading-tight font-medium">{target}</span>
          {info.current_version && <span className="text-xs text-muted-foreground">from {named(info.current_version)}</span>}
        </div>
        {info.release_url && (
          <a
            href={info.release_url}
            target="_blank"
            rel="noreferrer"
            className="mt-1 inline-flex items-center gap-0.5 text-xs text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
          >
            What's new
            <ArrowUpRight className="size-3" />
          </a>
        )}
        {busy ? (
          <p className="mt-3 text-[13px] text-foreground">Updating to {target}… Arza will reload when it's back.</p>
        ) : info.managed ? (
          <div className="mt-3 rounded-xl border border-ochre/40 bg-ochre-soft/40 p-3 text-[13px]">
            {failed && <p className="mb-1.5 text-foreground">The last try didn't finish: {last?.error || "it failed"}.</p>}
            <p className="text-foreground">Update Arza to {target}? The server snapshots your database and restarts.</p>
            <div className="mt-2.5 flex gap-2">
              <Button size="sm" onClick={() => trigger.mutate()}>
                {failed ? "Try again" : "Update now"}
              </Button>
              <Button size="sm" variant="ghost" onClick={() => setOpen(false)}>
                Cancel
              </Button>
            </div>
          </div>
        ) : (
          <p className="mt-3 text-[13px] text-foreground">{cantUpdate(info)}</p>
        )}
        {error && <p className="mt-2 text-xs text-destructive">{error}</p>}
      </PopoverContent>
    </Popover>
  )
}

export function cantUpdate(info: { launcher_old?: boolean }) {
  return info.launcher_old
    ? "This server's container image is too old to install it itself. Pull the current image, and updates work from here again."
    : "This server can't update itself: update it where you installed Arza."
}
