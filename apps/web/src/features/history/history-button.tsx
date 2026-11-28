import { useQueryClient } from "@tanstack/react-query"
import { formatDistanceToNow } from "date-fns"
import { History, Undo2 } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type Activity } from "@/api/client"
import { keys, useEntityActivity } from "@/api/hooks"
import { barButton } from "@/components/page"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { cn } from "@/lib/utils"

function useUndo() {
  const qc = useQueryClient()
  return async (a: Activity) => {
    try {
      await unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id: a.id } } }))
      for (const key of [["entity"], ["activity"], keys.tree, ["backlinks"], ["trash"], keys.calendarAll, ["search"]]) {
        qc.invalidateQueries({ queryKey: key })
      }
      toast.success("Change undone")
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Could not undo")
    }
  }
}

function describeActivity(a: Activity): string {
  const changes = (a.changes ?? {}) as Record<string, unknown>
  switch (a.action) {
    case "created":
      return "created this"
    case "deleted":
      return "moved this to the trash"
    case "restored":
      return "restored this from the trash"
    case "watched":
      return "watched this"
    case "unwatched":
      return "removed a viewing of this"
    case "refreshed":
      return "refreshed details of this"
    case "completed":
      return changes["properties.due_date"] ? "completed this (it repeats)" : "completed this"
    case "linked":
      return changes.type === "part_of"
        ? `added this to ${changes.target_title ?? "a series"}`
        : `related this to ${changes.target_title ?? "another title"}`
    case "unlinked":
      return changes.type === "part_of" ? "removed this from a series" : "removed a relation"
  }
  if ("order" in changes) return "reordered the series"
  if ("edition_id" in changes || "properties.edition_id" in changes) return "changed the edition"
  if (changes.undo_of) return "undid a change"
  if (a.action === "updated") return "edited this"
  const fields = Object.keys(changes).map((k) => {
    if (k === "parent_id") return "location"
    if (k.startsWith("properties.")) return k.slice("properties.".length).replace(/_/g, " ")
    return k
  })
  return fields.length ? `changed ${fields.join(", ")}` : "edited this"
}

export function HistoryButton({ entityId }: { entityId: string }) {
  const [open, setOpen] = useState(false)
  const { data: entries = [] } = useEntityActivity(entityId)
  const undo = useUndo()
  const [busy, setBusy] = useState<string | null>(null)

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button className={barButton} title="History" aria-label="History">
          <History />
          <span className="max-md:hidden">History</span>
        </button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-80 p-0">
        <div className="border-b px-3 py-2 text-xs font-medium text-muted-foreground">History</div>
        <ul className="max-h-80 overflow-y-auto py-1">
          {entries.length === 0 && <li className="px-3 py-2 text-sm text-muted-foreground">No changes yet.</li>}
          {entries.map((a) => {
            const who = a.actor_kind === "user" ? "You" : a.actor_label || a.actor_kind
            return (
              <li key={a.id} className="group flex items-start gap-2 px-3 py-2 text-sm hover:bg-accent/50">
                <div className="min-w-0 flex-1">
                  <div className="truncate">
                    <span className={cn("font-medium", a.actor_kind !== "user" && "text-link")}>{who}</span>{" "}
                    <span className="text-muted-foreground">{describeActivity(a)}</span>
                  </div>
                  <div className="text-xs text-muted-foreground" title={new Date(a.created_at).toLocaleString()}>
                    {formatDistanceToNow(new Date(a.created_at), { addSuffix: true })}
                  </div>
                </div>
                {!a.undone_at && (
                  <button
                    disabled={busy === a.id}
                    onClick={async () => {
                      setBusy(a.id)
                      await undo(a)
                      setBusy(null)
                    }}
                    className="flex shrink-0 items-center gap-1 rounded-[3px] px-1.5 py-1 text-xs text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-background hover:text-foreground disabled:opacity-50"
                    title="Undo this change"
                  >
                    <Undo2 className="size-3.5" />
                    Undo
                  </button>
                )}
              </li>
            )
          })}
        </ul>
      </PopoverContent>
    </Popover>
  )
}

/** Who changed a thing, newest first, each change signed (gold for Arza and other hands, ink for you) and undoable. */
function SignedHistory({ entityId, className }: { entityId: string; className?: string }) {
  const { data: entries = [] } = useEntityActivity(entityId)
  const undo = useUndo()
  const [busy, setBusy] = useState<string | null>(null)
  if (entries.length === 0) return null
  return (
    <section className={className}>
      <h2 className="text-[12px] font-semibold tracking-[0.09em] text-muted-foreground uppercase">Changes</h2>
      <ul className="mt-2">
        {entries.slice(0, 6).map((a) => {
          const mine = a.actor_kind === "user"
          const who = mine ? "You" : a.actor_label || a.actor_kind
          return (
            <li key={a.id} className="group grid grid-cols-[0.5rem_minmax(0,1fr)] gap-x-2.5 py-1.5 text-[14px] leading-snug">
              <span className={cn("mt-[0.4rem] size-2 rounded-full", mine ? "bg-ink-2" : "bg-gold")} />
              <span className="min-w-0">
                <span className="text-ink-2">
                  <span className="font-semibold text-foreground">{who}</span> {describeActivity(a)}
                </span>
                <span className="flex items-center gap-1.5 text-[13px] text-faint" title={new Date(a.created_at).toLocaleString()}>
                  {formatDistanceToNow(new Date(a.created_at), { addSuffix: true })}
                  {!a.undone_at && (
                    <button
                      disabled={busy === a.id}
                      onClick={async () => {
                        setBusy(a.id)
                        await undo(a)
                        setBusy(null)
                      }}
                      className="flex items-center gap-1 rounded-[3px] px-1 text-muted-foreground opacity-0 group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100 disabled:opacity-50 pointer-coarse:opacity-100"
                      title="Undo this change"
                    >
                      <Undo2 className="size-3" />
                      Undo
                    </button>
                  )}
                </span>
              </span>
            </li>
          )
        })}
      </ul>
    </section>
  )
}

/** The margin of a thing's page: who changed it. */
export function EntityMargin({ id }: { id: string }) {
  return (
    <div className="space-y-7 *:border-t *:pt-5 *:first:border-t-0 *:first:pt-0">
      <SignedHistory entityId={id} />
    </div>
  )
}
