import { useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { ArrowDown, ArrowUp, Layers, Plus, Trash2, X } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, ApiError, unwrap } from "@/api/client"
import { useUpdateEntity } from "@/api/hooks"
import { BackLink, Page, Section, TopBar } from "@/components/page"
import { mediaDoors, useBelongsTo } from "@/components/places"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { EntityNotes } from "@/features/editor/entity-notes"
import { useDocumentTitle } from "@/lib/document-title"
import { libraryKeys, mediaMeta, statusLabel, useLibrary } from "./api"
import { Poster, Progress, StatusDot } from "./bits"
import { kindInfo } from "./kinds"
import { seriesKeys, useCreateSeries, useSeriesDetail, useSetSeriesItems, type SeriesKind, type SeriesView } from "./series-api"

const md = mediaMeta

export function SeriesCard({ entry }: { entry: SeriesView }) {
  const first = entry.items[0]?.item
  const nextUp = entry.items.find((x) => (x.item.properties as Record<string, unknown>).status !== "done")?.item ?? first
  const coverItem = nextUp ?? first
  return (
    <Link to="/library/series/$id" params={{ id: entry.series.id }} className="group flex flex-col gap-2">
      <div className="relative pt-2 pr-2">
        <div className="pointer-events-none absolute top-0 right-0 bottom-2 left-2 rounded-md border bg-muted/80" />
        <div className="pointer-events-none absolute top-1 right-1 bottom-1 left-1 rounded-md border bg-card" />
        <div className="relative">
          <Poster
            src={coverItem ? md(coverItem, "thumb") : undefined}
            title={entry.series.title}
            kind={entry.kind}
            className="shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md"
          />
          <span className="absolute top-1.5 right-1.5 inline-flex items-center gap-1 rounded-md bg-background/90 px-1.5 py-0.5 text-[11px] font-medium tabular-nums shadow-sm backdrop-blur-xs">
            <Layers className="size-3" />
            {entry.done}/{entry.total}
          </span>
        </div>
      </div>
      {entry.total > 0 && <Progress done={entry.done} total={entry.total} />}
      <div className="min-w-0">
        <div className="truncate text-sm font-medium">{entry.series.title}</div>
        <div className="truncate text-xs text-muted-foreground">
          {kindInfo(entry.kind).plural} series · {entry.total} {entry.total === 1 ? "entry" : "entries"}
        </div>
      </div>
    </Link>
  )
}

export function CreateSeriesDialog({
  open,
  onOpenChange,
  defaultKind,
  initialTitle = "",
  initialItemId,
  onCreated,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  defaultKind: SeriesKind
  initialTitle?: string
  initialItemId?: string
  onCreated?: (id: string) => void
}) {
  const create = useCreateSeries()
  const setItems = useSetSeriesItems()
  const [title, setTitle] = useState(initialTitle)
  const [kind, setKind] = useState<SeriesKind>(defaultKind)
  const [collapse, setCollapse] = useState(false)

  const submit = async () => {
    if (!title.trim()) return
    const created = await create.mutateAsync({ title: title.trim(), kind, collapse })
    if (initialItemId) {
      await setItems.mutateAsync({ id: created.id, items: [{ id: initialItemId, position: 1 }] })
    }
    toast.success(`Created series “${created.title}”`)
    setTitle("")
    onOpenChange(false)
    onCreated?.(created.id)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>New series</DialogTitle>
        </DialogHeader>
        <div className="space-y-4 pt-2">
          <div className="space-y-1.5">
            <label className="text-xs font-medium text-muted-foreground">Series name</label>
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="A Song of Ice and Fire, Pirates of the Caribbean…"
              autoFocus
              onKeyDown={(e) => {
                if (e.key === "Enter") void submit()
              }}
            />
          </div>
          {!initialItemId && (
            <div className="space-y-1.5">
              <label className="text-xs font-medium text-muted-foreground">Media type</label>
              <div className="flex flex-wrap gap-1.5">
                {(["book", "movie", "show", "game", "podcast"] as SeriesKind[]).map((k) => (
                  <Button key={k} type="button" size="sm" variant={kind === k ? "default" : "outline"} onClick={() => setKind(k)}>
                    {kindInfo(k).plural}
                  </Button>
                ))}
              </div>
            </div>
          )}
          <div className="flex items-center justify-between gap-3 rounded-xl border px-3 py-2.5">
            <div>
              <div className="text-sm font-medium">Collapse on shelf</div>
              <div className="text-xs text-muted-foreground">Show one stacked card instead of each volume individually.</div>
            </div>
            <Switch checked={collapse} onCheckedChange={setCollapse} />
          </div>
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button disabled={!title.trim() || create.isPending || setItems.isPending} onClick={() => void submit()}>
              Create series
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}

export function SeriesPage() {
  const { id } = useParams({ from: "/app/library/series/$id" })
  const { data, error } = useSeriesDetail(id)
  useDocumentTitle(data?.series.title)
  if (error instanceof ApiError && error.status === 404) {
    return <div className="p-10 text-sm text-muted-foreground">This series doesn’t exist (or was deleted).</div>
  }
  if (!data) return null
  return <SeriesDetailView key={data.series.id} detail={data} />
}

function SeriesDetailView({ detail }: { detail: NonNullable<ReturnType<typeof useSeriesDetail>["data"]> }) {
  const update = useUpdateEntity()
  const setItems = useSetSeriesItems()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const info = kindInfo(detail.kind)
  const backLabel = mediaDoors.find((d) => d.to === info.path)?.label ?? info.plural
  useBelongsTo(info.path)

  const { data: candidates = [] } = useLibrary(detail.kind)
  const [title, setTitle] = useState(detail.series.title)
  const [picking, setPicking] = useState(false)
  const [filter, setFilter] = useState("")

  const memberIds = new Set(detail.items.map((x) => x.item.id))
  const available = candidates.filter(
    (c) => !memberIds.has(c.id) && (!filter.trim() || c.title.toLowerCase().includes(filter.trim().toLowerCase())),
  )

  const saveOrder = (next: { id: string; label?: string }[]) => {
    setItems.mutate({
      id: detail.series.id,
      items: next.map((x, idx) => ({ id: x.id, position: idx + 1, label: x.label })),
    })
  }

  const move = (idx: number, delta: number) => {
    const target = idx + delta
    if (target < 0 || target >= detail.items.length) return
    const next = detail.items.map((x) => ({ id: x.item.id, label: x.label }))
    const [picked] = next.splice(idx, 1)
    next.splice(target, 0, picked)
    saveOrder(next)
  }

  const removeEntry = (idx: number) => {
    const next = detail.items.filter((_, i) => i !== idx).map((x) => ({ id: x.item.id, label: x.label }))
    saveOrder(next)
  }

  const setLabel = (idx: number, label: string) => {
    const next = detail.items.map((x, i) => ({ id: x.item.id, label: i === idx ? label : x.label }))
    saveOrder(next)
  }

  const addEntry = (itemId: string) => {
    const next = [...detail.items.map((x) => ({ id: x.item.id, label: x.label })), { id: itemId }]
    saveOrder(next)
    setPicking(false)
    setFilter("")
  }

  const toggleCollapse = (on: boolean) => {
    update.mutate(
      { id: detail.series.id, properties: { kind: detail.kind, collapse: on } },
      {
        onSuccess: () => {
          qc.invalidateQueries({ queryKey: seriesKeys.all })
          qc.invalidateQueries({ queryKey: libraryKeys.all })
        },
      },
    )
  }

  const removeSeries = async () => {
    await unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id: detail.series.id } } }))
    qc.invalidateQueries({ queryKey: seriesKeys.all })
    qc.invalidateQueries({ queryKey: libraryKeys.all })
    navigate({ to: info.path })
    toast(`Deleted series “${detail.series.title}”`, {
      action: {
        label: "Undo",
        onClick: async () => {
          const [last] = (await unwrap(api.GET("/api/v1/activity", { params: { query: { entity_id: detail.series.id, limit: 1 } } }))) ?? []
          if (last?.action === "deleted") await unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id: last.id } } }))
          qc.invalidateQueries({ queryKey: seriesKeys.all })
        },
      },
    })
  }

  return (
    <Page>
      <TopBar back={<BackLink to={info.path} label={backLabel} />}>
        <Button size="sm" variant="outline" onClick={() => setPicking(true)}>
          <Plus className="size-3.5" /> Add {info.noun}
        </Button>
        <Button size="sm" variant="ghost" aria-label="Delete series" onClick={() => void removeSeries()}>
          <Trash2 className="size-4 text-muted-foreground" />
        </Button>
      </TopBar>

      <div className="mt-4 max-w-3xl space-y-6">
        <div className="space-y-3">
          <div className="flex items-center gap-2 text-xs text-muted-foreground">
            <Layers className="size-3.5" />
            <span>
              {info.plural} series · {detail.done} of {detail.total} completed
            </span>
          </div>
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            onBlur={() => {
              const trimmed = title.trim()
              if (trimmed && trimmed !== detail.series.title) {
                update.mutate(
                  { id: detail.series.id, title: trimmed },
                  { onSuccess: () => qc.invalidateQueries({ queryKey: seriesKeys.all }) },
                )
              }
            }}
            className="w-full bg-transparent font-serif text-[32px] leading-tight font-medium tracking-tight outline-none"
          />
          {detail.total > 0 && <Progress done={detail.done} total={detail.total} className="max-w-sm" />}
          <div className="flex items-center justify-between gap-4 rounded-xl border px-3.5 py-2.5">
            <div>
              <div className="text-sm font-medium">Collapse on {info.plural.toLowerCase()} shelf</div>
              <div className="text-xs text-muted-foreground">
                Group these entries into one stacked series card on the {info.plural.toLowerCase()} grid.
              </div>
            </div>
            <Switch checked={detail.collapse} onCheckedChange={toggleCollapse} />
          </div>
        </div>

        <Section
          title={`Entries (${detail.total})`}
          action={
            <Button size="sm" variant="outline" onClick={() => setPicking(true)}>
              <Plus className="size-3.5" /> Add {info.noun}
            </Button>
          }
        >
          {detail.items.length === 0 ? (
            <div className="rounded-xl border border-dashed p-6 text-center text-sm text-muted-foreground">
              No {info.plural.toLowerCase()} in this series yet. Add entries from your {info.plural.toLowerCase()} shelf.
            </div>
          ) : (
            <div className="divide-y rounded-xl border">
              {detail.items.map((entry, idx) => {
                const status = (entry.item.properties as Record<string, unknown>).status
                return (
                  <div key={entry.item.id} className="flex flex-wrap items-center gap-x-3 gap-y-2 p-3">
                    <span className="w-5 shrink-0 text-right text-xs font-medium text-muted-foreground tabular-nums">{idx + 1}</span>
                    <Link to="/library/$id" params={{ id: entry.item.id }} className="w-10 shrink-0">
                      <Poster src={md(entry.item, "thumb")} title={entry.item.title} kind={entry.item.type} />
                    </Link>
                    <div className="min-w-36 flex-1">
                      <Link to="/library/$id" params={{ id: entry.item.id }} className="block truncate text-sm font-medium hover:underline">
                        {entry.item.title}
                      </Link>
                      <div className="mt-0.5 flex items-center gap-1.5 text-xs text-muted-foreground">
                        {Boolean(status) && <StatusDot status={status} />}
                        <span>
                          {[status ? statusLabel(status, entry.item.type) : "", md(entry.item, "year")].filter(Boolean).join(" · ")}
                        </span>
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-2 max-sm:w-full max-sm:justify-between max-sm:pl-8">
                      <input
                        defaultValue={entry.label ?? ""}
                        placeholder={`#${idx + 1}`}
                        aria-label={`Volume label for ${entry.item.title}`}
                        onBlur={(e) => {
                          const v = e.target.value.trim()
                          if (v !== (entry.label ?? "")) setLabel(idx, v)
                        }}
                        className="w-24 rounded-md border bg-transparent px-2 py-1 text-xs outline-none focus:border-foreground max-sm:w-28"
                      />
                      <div className="flex shrink-0 items-center gap-0.5">
                        <button
                          type="button"
                          disabled={idx === 0 || setItems.isPending}
                          onClick={() => move(idx, -1)}
                          aria-label="Move up"
                          className="rounded-md p-1 text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-30"
                        >
                          <ArrowUp className="size-3.5" />
                        </button>
                        <button
                          type="button"
                          disabled={idx === detail.items.length - 1 || setItems.isPending}
                          onClick={() => move(idx, 1)}
                          aria-label="Move down"
                          className="rounded-md p-1 text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-30"
                        >
                          <ArrowDown className="size-3.5" />
                        </button>
                        <button
                          type="button"
                          disabled={setItems.isPending}
                          onClick={() => removeEntry(idx)}
                          aria-label="Remove from series"
                          className="rounded-md p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
                        >
                          <X className="size-3.5" />
                        </button>
                      </div>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </Section>

        <Section title="Series notes">
          <EntityNotes entity={detail.series} placeholder={`Your notes on ${detail.series.title}…`} />
        </Section>
      </div>

      <Dialog open={picking} onOpenChange={setPicking}>
        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>
              Add {info.noun} to {detail.series.title}
            </DialogTitle>
          </DialogHeader>
          <div className="space-y-3 pt-1">
            <Input
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder={`Filter your ${info.plural.toLowerCase()}…`}
              autoFocus
            />
            <div className="max-h-72 divide-y overflow-y-auto rounded-xl border">
              {available.length === 0 ? (
                <div className="p-4 text-center text-sm text-muted-foreground">
                  No other {info.plural.toLowerCase()} in your library yet.
                </div>
              ) : (
                available.map((c) => (
                  <button
                    key={c.id}
                    type="button"
                    onClick={() => addEntry(c.id)}
                    className="flex w-full items-center gap-3 p-2.5 text-left hover:bg-accent"
                  >
                    <Poster src={md(c, "thumb")} title={c.title} kind={c.type} className="w-8 shrink-0" />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm font-medium">{c.title}</div>
                      {Boolean(md(c, "year")) && <div className="text-xs text-muted-foreground">{String(md(c, "year"))}</div>}
                    </div>
                    <Plus className="size-4 shrink-0 text-muted-foreground" />
                  </button>
                ))
              )}
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </Page>
  )
}
