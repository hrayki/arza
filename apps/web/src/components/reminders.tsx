import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { format, formatDistanceToNow, isToday } from "date-fns"
import { Bell } from "lucide-react"
import { useState } from "react"
import { api, unwrap } from "@/api/client"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { useOpenEntity } from "@/lib/open-entity"
import { cn } from "@/lib/utils"
import type { components } from "@/api/schema"

export type Notification = components["schemas"]["Notification"]

export const notificationsKey = ["notifications"] as const

export const fetchNotifications = async () => (await unwrap(api.GET("/api/v1/notifications"))) ?? []

function useNotifications() {
  return useQuery({ queryKey: notificationsKey, queryFn: fetchNotifications, refetchInterval: 5 * 60_000 })
}

export function dueLine(n: Notification) {
  const due = /^Due (\d{4}-\d{2}-\d{2}) (\d{2}:\d{2})$/.exec(n.body)
  if (!due) return n.body
  const at = new Date(`${due[1]}T${due[2]}`)
  if (Number.isNaN(at.getTime())) return n.body
  return isToday(at) ? `Due at ${due[2]}` : `Due ${format(at, "EEE d MMM")}, ${due[2]}`
}

/** Tasks that came due: a bell with a mark while some are unseen, and the latest of them under it. Opening it marks
 * them seen. */
export function Reminders({
  className,
  align = "start",
  side = "top",
}: {
  className?: string
  align?: "start" | "end"
  side?: "top" | "bottom" | "right"
}) {
  const qc = useQueryClient()
  const openEntity = useOpenEntity()
  const [open, setOpen] = useState(false)
  const { data = [] } = useNotifications()
  const unread = data.filter((n) => !n.read_at)
  const read = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/notifications/read", { body: {} })),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationsKey }),
    meta: { quiet: true },
  })
  const label = unread.length ? `Reminders, ${unread.length} new` : "Reminders"
  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next && unread.length) read.mutate()
      }}
    >
      <PopoverTrigger asChild>
        <button title={label} aria-label={label} className={cn("relative", className)}>
          <Bell className="size-4" strokeWidth={1.7} />
          {unread.length > 0 && <span className="absolute top-1.5 right-1.5 size-2 rounded-full bg-rubric ring-2 ring-background" />}
        </button>
      </PopoverTrigger>
      <PopoverContent align={align} side={side} className="w-80 p-0 max-md:w-[calc(100vw-1.5rem)]">
        <div className="flex h-11 items-center border-b px-4">
          <h2 className="font-serif text-[18px] leading-none font-medium">Reminders</h2>
        </div>
        {data.length === 0 ? (
          <p className="px-4 py-4 text-sm text-muted-foreground">Nothing yet. A task with a due time reminds you here when it comes due.</p>
        ) : (
          <ul className="max-h-96 overflow-y-auto py-1">
            {data.slice(0, 20).map((n) => (
              <li key={n.id}>
                <button
                  onClick={() => {
                    setOpen(false)
                    if (unread.length) read.mutate()
                    if (n.entity_id) void openEntity(n.entity_id)
                  }}
                  className="flex w-full items-start gap-2.5 px-4 py-2 text-left hover:bg-accent/60"
                >
                  <span className={cn("mt-1.5 size-1.5 shrink-0 rounded-full", n.read_at ? "bg-transparent" : "bg-rubric")} />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-medium">{n.title || "Untitled task"}</span>
                    <span className="block text-xs text-muted-foreground">
                      {dueLine(n)} · {formatDistanceToNow(new Date(n.created_at), { addSuffix: true })}
                    </span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </PopoverContent>
    </Popover>
  )
}
