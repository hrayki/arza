import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import { differenceInCalendarDays, formatDistanceToNow, isToday, isYesterday } from "date-fns"
import { History, RotateCcw } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { keys, refresh } from "@/api/keys"
import type { Action, Activity } from "@/api/schema"
import { Card, IconChip, Page, PageHeader } from "@/components/page"
import { Button } from "@/components/ui/button"
import { useOpenEntity } from "@/lib/open-entity"
import { lookOf } from "@/lib/type-icon"
import { cn } from "@/lib/utils"

const pageSize = 50

type Show = "all" | "deleted"

const shows = [
  ["all", "Everything"],
  ["deleted", "Deleted"],
] as const

const did: Record<Action, string> = {
  created: "added",
  updated: "changed",
  deleted: "deleted",
  linked: "linked",
  unlinked: "unlinked",
  fetched: "fetched",
  shared: "shared",
  requested: "requested",
  downloaded: "downloaded",
  started: "started",
}

const undoable: Action[] = ["created", "updated", "deleted", "linked", "unlinked"]

export function ActivityPage() {
  const qc = useQueryClient()
  const open = useOpenEntity()
  const [show, setShow] = useState<Show>("all")
  const { data, isLoading, hasNextPage, fetchNextPage, isFetchingNextPage } = useInfiniteQuery({
    queryKey: [...keys.activity, "recent", show],
    initialPageParam: 0,
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET("/api/v1/activity", {
          params: { query: { limit: pageSize, offset: pageParam, action: show === "deleted" ? show : undefined } },
        }),
      ),
    getNextPageParam: (last, pages) => (last.length < pageSize ? undefined : pages.length * pageSize),
  })
  const items = data?.pages.flat() ?? []

  const undo = useMutation({
    mutationFn: (a: Activity) => unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id: a.id } } })),
    onSuccess: (_res, a) => {
      refresh(qc, a.changes.type)
      if (a.entity_id) void qc.invalidateQueries({ queryKey: keys.entity(a.entity_id) })
      toast.success(a.action === "deleted" ? "Restored" : "Undone")
    },
  })

  const groups = new Map<string, Activity[]>()
  for (const a of items) {
    const d = new Date(a.created_at)
    const k = isToday(d) ? "Today" : isYesterday(d) ? "Yesterday" : differenceInCalendarDays(new Date(), d) < 7 ? "This week" : "Earlier"
    groups.set(k, [...(groups.get(k) ?? []), a])
  }

  return (
    <Page>
      <PageHeader title="Recent activity" tabs={{ value: show, options: shows, onChange: setShow }} />
      {!isLoading && items.length === 0 && (
        <div className="flex flex-col items-center py-24 text-center text-sm text-muted-foreground">
          <History className="mb-3 size-8 opacity-40" />
          {show === "deleted" ? "Nothing deleted." : "Nothing has changed yet."}
        </div>
      )}
      <div className="flex flex-col gap-6">
        {[...groups.entries()].map(([label, list]) => (
          <Card key={label} title={label}>
            <ul className="-mx-2 -my-1">
              {list.map((a) => {
                const { name, icon, color } = lookOf(a.changes.type)
                const title = a.changes.title || "Untitled"
                const who = a.actor_kind === "user" ? "You" : a.actor_label || "An app"
                const gone = a.action === "deleted" ? !a.undone_at : a.action === "created" && !!a.undone_at
                const setting = a.changes.type === "settings"
                const fetched = a.action === "fetched"
                const canUndo = setting || (!!a.entity_id && undoable.includes(a.action))
                const body = (
                  <>
                    <IconChip icon={icon} color={color} className="size-8 rounded-md" />
                    <div className="min-w-0 flex-1">
                      <div className={cn("text-sm font-medium", fetched ? "break-all" : "truncate")}>{title}</div>
                      <div className="truncate text-xs text-muted-foreground">
                        {setting ? `${who} changed this setting` : `${who} ${did[a.action]} this ${name.toLowerCase()}`} ·{" "}
                        {formatDistanceToNow(new Date(a.created_at), { addSuffix: true })}
                      </div>
                    </div>
                  </>
                )
                return (
                  <li key={a.id} className="group flex items-center gap-3 rounded-md px-2 py-1.5 hover:bg-accent/50">
                    {gone || !a.entity_id ? (
                      <div className="flex min-w-0 flex-1 items-center gap-3">{body}</div>
                    ) : (
                      <button onClick={() => open(a.entity_id!)} className="flex min-w-0 flex-1 items-center gap-3 text-left">
                        {body}
                      </button>
                    )}
                    {!canUndo ? null : a.undone_at ? (
                      <span className="px-2 text-xs text-muted-foreground">Undone</span>
                    ) : (
                      <Button
                        variant="ghost"
                        size="sm"
                        className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100 max-md:opacity-100 max-sm:px-2"
                        disabled={undo.isPending}
                        onClick={() => undo.mutate(a)}
                        aria-label={`${a.action === "deleted" ? "Restore" : "Undo"} ${title}`}
                      >
                        <RotateCcw className="size-3.5" />
                        <span className="max-sm:hidden">{a.action === "deleted" ? "Restore" : "Undo"}</span>
                      </Button>
                    )}
                  </li>
                )
              })}
            </ul>
          </Card>
        ))}
      </div>
      {hasNextPage && (
        <div className="mt-6 flex justify-center">
          <Button variant="outline" size="sm" disabled={isFetchingNextPage} onClick={() => fetchNextPage()}>
            {isFetchingNextPage ? "Loading…" : "Show earlier"}
          </Button>
        </div>
      )}
    </Page>
  )
}
