import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { RotateCcw } from "lucide-react"
import { toast } from "sonner"
import { api, unwrap, unwrapList } from "@/api/client"
import { Card, EmptyState, Page, PageHeader } from "@/components/page"
import { Button } from "@/components/ui/button"
import { fmtRelative } from "@/lib/format"

export function ActivityPage() {
  const qc = useQueryClient()
  const { data = [], isLoading } = useQuery({
    queryKey: ["activity"],
    queryFn: () => unwrapList(api.GET("/api/v1/activity", { params: { query: { limit: 80 } } })),
  })

  const undo = useMutation({
    mutationFn: (id: string) => unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id } } })),
    onSuccess: () => {
      toast.success("Change undone")
      void qc.invalidateQueries()
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Could not undo"),
  })

  return (
    <Page>
      <PageHeader
        title="Recent activity"
        count={data.length}
        description="Every change made in your library, by you or a connected AI, with one-click undo."
      />
      {isLoading ? (
        <p className="text-sm text-muted-foreground">Loading...</p>
      ) : data.length === 0 ? (
        <EmptyState title="Nothing recorded yet" body="Create a note, add a task, or connect your AI to see changes appear here." />
      ) : (
        <Card className="divide-y p-0">
          {data.map((a) => {
            const changes = (a.changes ?? {}) as Record<string, unknown>
            const itemTitle = typeof changes.title === "string" ? changes.title : "Item"
            const itemType = typeof changes.type === "string" ? changes.type : ""
            return (
              <div key={a.id} className="flex items-center justify-between gap-3 px-4 py-3">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="rounded-full bg-secondary px-2 py-0.5 text-[11px] font-medium">
                      {a.actor_kind === "client" ? a.actor_label || "AI" : "You"}
                    </span>
                    <span className="text-sm text-muted-foreground">{a.action}</span>
                    <span className="truncate text-sm font-medium text-foreground">{itemTitle}</span>
                    {itemType && <span className="text-xs text-muted-foreground">({itemType})</span>}
                  </div>
                  <p className="mt-0.5 text-xs text-muted-foreground">{fmtRelative(a.created_at)}</p>
                </div>
                {a.undone_at ? (
                  <span className="text-xs text-muted-foreground">Undone</span>
                ) : (
                  <Button variant="ghost" size="sm" onClick={() => undo.mutate(a.id)} disabled={undo.isPending}>
                    <RotateCcw className="size-3.5" />
                    Undo
                  </Button>
                )}
              </div>
            )
          })}
        </Card>
      )}
    </Page>
  )
}
