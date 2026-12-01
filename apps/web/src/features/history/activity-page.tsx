import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import { differenceInCalendarDays, formatDistanceToNow, isToday, isYesterday } from "date-fns"
import { History, Monitor, RotateCcw, Settings } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type Activity } from "@/api/client"
import { Card, IconChip, Page, PageHeader } from "@/components/page"
import { Button } from "@/components/ui/button"
import { useOpenEntity } from "@/lib/open-entity"
import { typeColor, typeIcon, typeName } from "@/lib/type-icon"

const pageSize = 50

type Show = "all" | "deleted"

const shows = [
  ["all", "Everything"],
  ["deleted", "Deleted"],
] as const

const did: Record<string, string> = { created: "added", updated: "changed", deleted: "deleted", linked: "linked", unlinked: "unlinked" }

const text = (v: unknown) => (typeof v === "string" ? v : "")

export function ActivityPage() {
  const qc = useQueryClient()
  const open = useOpenEntity()
  const [show, setShow] = useState<Show>("all")
  const { data, isLoading, hasNextPage, fetchNextPage, isFetchingNextPage } = useInfiniteQuery({
    queryKey: ["activity", "recent", show],
    initialPageParam: 0,
    queryFn: async ({ pageParam }) =>
      (await unwrap(
        api.GET("/api/v1/activity", {
          params: { query: { limit: pageSize, offset: pageParam, ...(show === "deleted" ? { action: "deleted" as const } : {}) } },
        }),
      )) ?? [],
    getNextPageParam: (last, pages) => (last.length < pageSize ? undefined : pages.length * pageSize),
  })
  const items = data?.pages.flat() ?? []

  const undo = useMutation({
    mutationFn: (a: Activity) => unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id: a.id } } })),
    onSuccess: (_res, a) => {
      qc.invalidateQueries()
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
                const type = text(a.changes.type)
                const title = text(a.changes.title) || "Untitled"
                const who = a.actor_kind === "user" ? "You" : a.actor_label || "An app"
                const gone = a.action === "deleted" ? !a.undone_at : a.action === "created" && !!a.undone_at
                const computer = type === "computer"
                const setting = type === "settings"
                const undoable = !!a.entity_id || setting
                const outcome = text(a.changes.outcome)
                const body = (
                  <>
                    <IconChip
                      icon={computer ? Monitor : setting ? Settings : typeIcon(type)}
                      color={typeColor(type)}
                      className="size-8 rounded-md"
                    />
                    <div className="min-w-0 flex-1">
                      <div className={computer ? "truncate font-mono text-sm" : "truncate text-sm font-medium"}>{title}</div>
                      <div className="truncate text-xs text-muted-foreground">
                        {computer
                          ? `${who} ${a.action} this on ${text(a.changes.computer) || "a computer"}`
                          : setting
                            ? `${who} changed this setting`
                            : `${who} ${did[a.action] ?? a.action} this ${typeName(type).toLowerCase()}`}{" "}
                        · {formatDistanceToNow(new Date(a.created_at), { addSuffix: true })}
                        {computer && outcome && ` · ${outcome}`}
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
                    {!undoable ? null : a.undone_at ? (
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
