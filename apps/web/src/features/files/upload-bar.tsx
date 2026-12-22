import { useNavigate } from "@tanstack/react-router"
import { Check, Loader2, RotateCw, TriangleAlert, X } from "lucide-react"
import { useOpenEntity } from "@/lib/open-entity"
import { cn, counted, plural } from "@/lib/utils"
import { formatSize } from "./api"
import { clearUploads, retryUploads, stopUploads, useUploads, type UploadItem } from "./uploads"

const names = (items: UploadItem[]) =>
  items.length <= 2 ? items.map((i) => i.name).join(", ") : `${items[0].name} and ${counted(items.length - 1)} more`

const files = (n: number) => plural(n, "file")

export function UploadBar({ compact }: { compact?: boolean }) {
  const { items, reading, active } = useUploads()
  const openEntity = useOpenEntity()
  const navigate = useNavigate()
  if (!active && items.length === 0) return null

  const count = (state: UploadItem["state"]) => items.filter((i) => i.state === state)
  const sending = count("sending")
  const done = count("done")
  const known = count("known")
  const failed = count("failed")
  const stopped = count("stopped")
  const finished = items.length - sending.length - count("waiting").length
  const size = items.reduce((n, i) => n + i.size, 0)
  const sent = items.reduce((n, i) => n + (i.state === "sending" || i.state === "waiting" ? i.sent : i.size), 0)
  const fraction = items.length === 0 ? 0 : size > 0 ? sent / size : finished / items.length
  const left = failed.length + stopped.length
  const kept = [...done, ...known]
  const show = () => {
    const only = kept.length === 1 ? kept[0].made : undefined
    if (only) void openEntity(only)
    else void navigate({ to: "/files", search: kept[0]?.folder ? { folder: kept[0].folder } : {} })
    clearUploads()
  }

  let title: string
  let detail = ""
  if (active && items.length === 0) {
    title = "Reading what you dropped…"
  } else if (active) {
    title =
      items.length === 1
        ? `Uploading ${items[0].name}`
        : `Uploading ${counted(Math.min(finished + 1, items.length))} of ${counted(items.length)}`
    detail =
      items.length === 1
        ? `${formatSize(sent) || "0 KB"} of ${formatSize(size) || "0 KB"}`
        : sending.length > 0
          ? names(sending)
          : reading > 0
            ? "Reading more…"
            : ""
  } else if (left > 0) {
    title = stopped.length > 0 ? "Upload stopped" : `${files(failed.length)} didn't upload`
    detail = [
      stopped.length > 0
        ? `${counted(done.length + known.length)} of ${counted(items.length)} uploaded`
        : `${names(failed)}: ${failed[0].error}`,
      stopped.length > 0 && failed.length > 0 ? `${failed.length} failed` : "",
    ]
      .filter(Boolean)
      .join(" · ")
  } else if (done.length === 0) {
    title = "Already in your files"
    detail = names(known)
  } else {
    title = done.length === 1 ? `Uploaded ${done[0].name}` : `Uploaded ${files(done.length)}`
    detail =
      known.length > 0 ? `${known.length === 1 ? known[0].name + " was" : counted(known.length) + " were"} already in your files` : ""
  }

  const button = cn(
    "flex shrink-0 items-center gap-1.5 rounded-md px-2.5 text-xs font-medium text-muted-foreground hover:bg-accent hover:text-foreground",
    compact ? "h-10" : "h-8",
  )
  const meter = (
    <div className="h-1 w-full overflow-hidden rounded-full bg-muted" role="progressbar" aria-valuenow={Math.round(fraction * 100)}>
      <div className="h-full rounded-full bg-ochre" style={{ width: `${fraction * 100}%` }} />
    </div>
  )
  return (
    <div className={cn("shrink-0 border-t bg-background print:hidden", compact ? "px-3 py-2" : "px-4 py-2")} aria-live="polite">
      {compact && active && <div className="mb-2">{meter}</div>}
      <div className="flex items-center gap-3">
        <span
          className={cn(
            "flex size-8 shrink-0 items-center justify-center rounded-full",
            !active && left > 0 ? "bg-destructive/10 text-destructive" : "bg-ochre-soft text-ochre",
          )}
        >
          {active ? (
            <Loader2 className="size-4 animate-spin" />
          ) : left > 0 ? (
            <TriangleAlert className="size-4" />
          ) : (
            <Check className="size-4" />
          )}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-medium">{title}</span>
          {detail && <span className="block truncate text-xs text-muted-foreground">{detail}</span>}
        </span>
        {active && !compact && (
          <span className="flex w-64 items-center gap-2 max-lg:w-40">
            {meter}
            <span className="w-9 shrink-0 text-right text-[11px] text-muted-foreground tabular-nums">{Math.round(fraction * 100)}%</span>
          </span>
        )}
        {active && compact && <span className="text-[11px] text-muted-foreground tabular-nums">{Math.round(fraction * 100)}%</span>}
        {active ? (
          <button className={button} onClick={stopUploads}>
            Stop
          </button>
        ) : (
          <>
            {left > 0 && (
              <button className={button} onClick={retryUploads}>
                <RotateCw className="size-3.5" />
                Try again
              </button>
            )}
            {kept.length > 0 && (
              <button className={button} onClick={show}>
                Open
              </button>
            )}
            <button className={cn(button, "px-2")} onClick={clearUploads} aria-label="Close">
              <X className="size-4" />
            </button>
          </>
        )}
      </div>
    </div>
  )
}
