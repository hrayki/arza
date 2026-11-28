import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Check, CheckCircle2, Circle, Plus, Search, Trash2, X } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, unwrapList, type EntitySummary } from "@/api/client"
import { Card, EmptyState, FilterChips, Page, PageHeader, PageTools } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Select } from "@/components/ui/select"
import { coverUrl } from "@/lib/format"
import { cn } from "@/lib/utils"

type MediaKind = "book" | "movie" | "show" | "game" | "podcast" | "article"

const STATUS_LABELS: Record<string, string> = {
  want: "Want",
  in_progress: "In progress",
  done: "Done",
  dropped: "Dropped",
}

export function MediaPage({ title, kinds }: { title: string; kinds: MediaKind[] }) {
  const qc = useQueryClient()
  const [activeKind, setActiveKind] = useState<MediaKind>(kinds[0])
  const [statusFilter, setStatusFilter] = useState<string>("all")
  const [searchOpen, setSearchOpen] = useState(false)
  const [q, setQ] = useState("")
  const [submittedQ, setSubmittedQ] = useState("")
  const [selectedItem, setSelectedItem] = useState<EntitySummary | null>(null)

  const { data: items = [] } = useQuery({
    queryKey: ["entities", activeKind],
    queryFn: () => unwrapList(api.GET("/api/v1/entities", { params: { query: { type: activeKind, limit: 300 } } })),
  })

  const catalogQuery = useQuery({
    queryKey: ["catalog", activeKind, submittedQ],
    enabled: searchOpen && submittedQ.trim().length > 0,
    queryFn: () => unwrapList(api.GET("/api/v1/catalog/search", { params: { query: { kind: activeKind, q: submittedQ.trim() } } })),
  })

  const episodesQuery = useQuery({
    queryKey: ["episodes", selectedItem?.id],
    enabled: Boolean(selectedItem && (selectedItem.type === "show" || selectedItem.type === "podcast")),
    queryFn: () =>
      unwrapList(api.GET("/api/v1/entities", { params: { query: { type: "episode", parent_id: selectedItem!.id, limit: 300 } } })),
  })

  const articleCopyQuery = useQuery({
    queryKey: ["article-copy", selectedItem?.id],
    enabled: Boolean(selectedItem && selectedItem.type === "article"),
    queryFn: () => unwrap(api.GET("/api/v1/articles/{id}/copy", { params: { path: { id: selectedItem!.id } } })),
  })

  const addFromCatalog = useMutation({
    mutationFn: (providerId: string) =>
      unwrap(api.POST("/api/v1/catalog/add", { body: { kind: activeKind, provider_id: providerId, status: "want" } })),
    onSuccess: (res) => {
      toast.success(res.existed ? "Already in your library" : `Added ${res.entity?.title ?? "item"}`)
      setSearchOpen(false)
      setQ("")
      setSubmittedQ("")
      void qc.invalidateQueries({ queryKey: ["entities", activeKind] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Could not add item"),
  })

  const addManual = useMutation({
    mutationFn: (name: string) =>
      unwrap(api.POST("/api/v1/entities", { body: { type: activeKind, title: name, properties: { status: "want" } } })),
    onSuccess: () => {
      setSearchOpen(false)
      setQ("")
      setSubmittedQ("")
      void qc.invalidateQueries({ queryKey: ["entities", activeKind] })
    },
  })

  const setStatus = useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { properties: { status } } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["entities", activeKind] }),
  })

  const toggleEpisode = useMutation({
    mutationFn: ({ id, done }: { id: string; done: boolean }) =>
      unwrap(api.POST("/api/v1/episodes/{id}/done", { params: { path: { id } }, body: { done } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["episodes", selectedItem?.id] }),
  })

  const remove = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id } } })),
    onSuccess: () => {
      if (selectedItem) setSelectedItem(null)
      void qc.invalidateQueries({ queryKey: ["entities", activeKind] })
    },
  })

  const visible = items.filter((it) => {
    if (statusFilter === "all") return true
    return (it.properties?.status as string | undefined) === statusFilter
  })

  const sortedEpisodes = [...(episodesQuery.data ?? [])].sort((a, b) => {
    const sa = Number(a.properties?.season ?? 0)
    const sb = Number(b.properties?.season ?? 0)
    if (sa !== sb) return sa - sb
    return Number(a.properties?.number ?? 0) - Number(b.properties?.number ?? 0)
  })

  return (
    <Page>
      <PageHeader
        title={title}
        count={visible.length}
        tabs={
          kinds.length > 1
            ? {
                value: activeKind,
                options: kinds.map((k) => [k, k === "movie" ? "Movies" : "Shows"] as const),
                onChange: (v) => {
                  setActiveKind(v)
                  setSelectedItem(null)
                },
              }
            : undefined
        }
        actions={
          <Button size="sm" onClick={() => setSearchOpen((v) => !v)}>
            <Plus className="size-4" />
            Add {activeKind}
          </Button>
        }
      />

      <PageTools
        left={
          <FilterChips
            value={statusFilter}
            options={[
              ["all", "All"],
              ["want", "Want"],
              ["in_progress", "In progress"],
              ["done", "Done"],
              ["dropped", "Dropped"],
            ]}
            onChange={setStatusFilter}
          />
        }
      />

      {searchOpen && (
        <Card className="mb-6">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (activeKind === "article" && q.startsWith("http")) {
                addFromCatalog.mutate(q.trim())
              } else {
                setSubmittedQ(q.trim())
              }
            }}
            className="flex flex-wrap items-center gap-2"
          >
            <Input
              autoFocus
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder={activeKind === "article" ? "Paste article URL..." : `Search ${activeKind} catalog...`}
              className="min-w-52 flex-1"
            />
            <Button type="submit" disabled={!q.trim() || addFromCatalog.isPending}>
              <Search className="size-4" />
              {activeKind === "article" ? "Save URL" : "Search"}
            </Button>
            {q.trim() && activeKind !== "article" && (
              <Button type="button" variant="outline" onClick={() => addManual.mutate(q.trim())}>
                Add manually
              </Button>
            )}
            <Button type="button" variant="ghost" size="icon-sm" onClick={() => setSearchOpen(false)}>
              <X className="size-4" />
            </Button>
          </form>

          {catalogQuery.isFetching && <p className="mt-3 text-sm text-muted-foreground">Searching catalog...</p>}
          {(catalogQuery.data?.length ?? 0) > 0 && (
            <div className="mt-4 divide-y">
              {catalogQuery.data!.map((r) => (
                <div key={`${r.provider}:${r.id}`} className="flex items-center justify-between gap-3 py-2.5">
                  <div className="flex min-w-0 items-center gap-3">
                    {r.image && <img src={r.image} alt="" className="h-12 w-9 shrink-0 rounded-[3px] object-cover" />}
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium">
                        {r.title} {r.year ? <span className="text-muted-foreground">({r.year})</span> : null}
                      </p>
                      {r.overview && <p className="line-clamp-1 text-xs text-muted-foreground">{r.overview}</p>}
                    </div>
                  </div>
                  <Button size="sm" variant="outline" onClick={() => addFromCatalog.mutate(r.id)} disabled={addFromCatalog.isPending}>
                    Add
                  </Button>
                </div>
              ))}
            </div>
          )}
        </Card>
      )}

      {selectedItem && (
        <Card
          title={selectedItem.title}
          className="mb-6"
          actions={
            <Button variant="ghost" size="icon-sm" onClick={() => setSelectedItem(null)}>
              <X className="size-4" />
            </Button>
          }
        >
          {(selectedItem.type === "show" || selectedItem.type === "podcast") && (
            <div className="max-h-80 divide-y overflow-y-auto">
              {sortedEpisodes.length === 0 ? (
                <p className="text-sm text-muted-foreground">No episodes synced.</p>
              ) : (
                sortedEpisodes.map((ep) => {
                  const done = Boolean(ep.properties?.done)
                  const s = Number(ep.properties?.season ?? 0)
                  const n = Number(ep.properties?.number ?? 0)
                  return (
                    <button
                      key={ep.id}
                      type="button"
                      onClick={() => toggleEpisode.mutate({ id: ep.id, done: !done })}
                      className="flex w-full items-center gap-3 py-2 text-left hover:bg-accent/40"
                    >
                      {done ? (
                        <CheckCircle2 className="size-4 shrink-0 text-earth" />
                      ) : (
                        <Circle className="size-4 shrink-0 text-muted-foreground" />
                      )}
                      <span className="w-16 shrink-0 text-xs text-muted-foreground tabular-nums">{s > 0 ? `S${s}E${n}` : `#${n}`}</span>
                      <span className={cn("truncate text-sm", done && "text-muted-foreground line-through")}>{ep.title}</span>
                    </button>
                  )
                })
              )}
            </div>
          )}
          {selectedItem.type === "article" && articleCopyQuery.data?.html && (
            <div
              className="prose max-h-96 max-w-none overflow-y-auto font-serif text-[17px]"
              dangerouslySetInnerHTML={{ __html: articleCopyQuery.data.html }}
            />
          )}
        </Card>
      )}

      {visible.length === 0 ? (
        <EmptyState title={`No ${activeKind}s yet`} body="Search the open catalog or add an item manually." />
      ) : (
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-5">
          {visible.map((it) => {
            const img = coverUrl(it.metadata as Record<string, unknown> | undefined, "s")
            const status = (it.properties?.status as string | undefined) ?? "want"
            const isDone = status === "done"
            const year = (it.metadata as Record<string, unknown> | undefined)?.year
            return (
              <div key={it.id} className="flex flex-col overflow-hidden rounded-xl border bg-card">
                <button type="button" onClick={() => setSelectedItem(it)} className="relative aspect-[2/3] w-full bg-secondary text-left">
                  {img ? (
                    <img src={img} alt={it.title} loading="lazy" className="size-full object-cover" />
                  ) : (
                    <div className="flex size-full items-end p-3">
                      <span className="font-serif text-[18px] leading-tight font-medium">{it.title}</span>
                    </div>
                  )}
                  <span
                    className={cn(
                      "absolute top-2 right-2 flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium",
                      isDone ? "bg-earth text-background" : "bg-background/90 text-foreground",
                    )}
                  >
                    {isDone && <Check className="size-3" />}
                    {STATUS_LABELS[status] ?? status}
                  </span>
                </button>
                <div className="flex flex-1 flex-col justify-between gap-2 p-3">
                  <div>
                    <p className="line-clamp-2 text-sm leading-snug font-medium">{it.title}</p>
                    {Boolean(year) && <p className="text-xs text-muted-foreground tabular-nums">{String(year)}</p>}
                  </div>
                  <div className="flex items-center gap-1">
                    <Select
                      value={status}
                      onChange={(v) => setStatus.mutate({ id: it.id, status: v })}
                      size="sm"
                      className="flex-1 text-xs"
                      options={[
                        { value: "want", label: "Want" },
                        { value: "in_progress", label: "In progress" },
                        { value: "done", label: "Done" },
                        { value: "dropped", label: "Dropped" },
                      ]}
                    />
                    <Button variant="ghost" size="icon-xs" onClick={() => remove.mutate(it.id)} aria-label="Delete">
                      <Trash2 className="size-3.5 text-muted-foreground" />
                    </Button>
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      )}
    </Page>
  )
}
