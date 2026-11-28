import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { differenceInCalendarDays, formatDistanceToNow, isToday, isYesterday } from "date-fns"
import { RotateCcw, Trash2 } from "lucide-react"
import { typeColor, typeIcon, typeName } from "@/lib/type-icon"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/hooks"
import { Card, IconChip, Page, PageHeader } from "@/components/page"
import { Button } from "@/components/ui/button"

export const trashKey = ["trash"] as const

type Trashed = { id: string; title: string; type: string; deleted_at: string }

export function TrashPage() {
  const qc = useQueryClient()
  const { data: items = [], isLoading } = useQuery({
    queryKey: trashKey,
    queryFn: async () =>
      ((await unwrap(api.GET("/api/v1/activity", { params: { query: { limit: 200 } } }))) ?? [])
        .filter((a) => a.action === "deleted" && !a.undone_at && a.entity_id)
        .map((a): Trashed => ({
          id: a.id,
          title: typeof a.changes.title === "string" ? a.changes.title : "",
          type: typeof a.changes.type === "string" ? a.changes.type : "",
          deleted_at: a.created_at,
        })),
  })
  const refresh = () => {
    for (const key of [trashKey, keys.tree, keys.calendarAll, ["search"], ["entity"], ["backlinks"], ["activity"]]) {
      qc.invalidateQueries({ queryKey: key })
    }
  }
  const restore = useMutation({
    mutationFn: (id: string) => unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id } } })),
    onSuccess: () => {
      refresh()
      toast.success("Restored")
    },
  })

  const groups = new Map<string, typeof items>()
  for (const it of items) {
    const d = new Date(it.deleted_at)
    const k = isToday(d) ? "Today" : isYesterday(d) ? "Yesterday" : differenceInCalendarDays(new Date(), d) < 7 ? "This week" : "Earlier"
    groups.set(k, [...(groups.get(k) ?? []), it])
  }

  return (
    <Page>
      <PageHeader title="Trash" count={items.length || undefined} counted="deleted" />
      {!isLoading && items.length === 0 && (
        <div className="flex flex-col items-center py-24 text-center text-sm text-muted-foreground">
          <Trash2 className="mb-3 size-8 opacity-40" />
          The trash is empty.
        </div>
      )}
      <div className="flex flex-col gap-6">
        {[...groups.entries()].map(([label, list]) => (
          <Card key={label} title={label}>
            <ul className="-mx-2 -my-1">
              {list.map((it) => {
                return (
                  <li key={it.id} className="group flex items-center gap-3 rounded-md px-2 py-1.5 hover:bg-accent/50">
                    <IconChip icon={typeIcon(it.type)} color={typeColor(it.type)} className="size-8 rounded-md" />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm font-medium">{it.title || "Untitled"}</div>
                      <div className="truncate text-xs text-muted-foreground">
                        {typeName(it.type)} · {formatDistanceToNow(new Date(it.deleted_at), { addSuffix: true })}
                      </div>
                    </div>
                    <Button
                      variant="ghost"
                      size="sm"
                      className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100 max-md:opacity-100 max-sm:px-2"
                      disabled={restore.isPending}
                      onClick={() => restore.mutate(it.id)}
                      aria-label={`Restore ${it.title || "Untitled"}`}
                    >
                      <RotateCcw className="size-3.5" />
                      <span className="max-sm:hidden">Restore</span>
                    </Button>
                  </li>
                )
              })}
            </ul>
          </Card>
        ))}
      </div>
    </Page>
  )
}
