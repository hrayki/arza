import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowUpRight, Link2, Plus, Search, Unlink } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { Section } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { useOpenEntity } from "@/lib/open-entity"

const linksKey = (id: string) => ["entity-links", id] as const

const typeLabel: Record<string, string> = {
  note: "Note",
  file: "File",
  book: "Book",
  movie: "Movie",
  show: "Show",
  game: "Game",
  podcast: "Podcast",
  article: "Article",
  task: "Task",
  event: "Event",
  transaction: "Transaction",
  workout: "Workout",
  album: "Album",
  artist: "Artist",
}

export function EntityLinksSection({ entityId, className = "mt-8" }: { entityId: string; className?: string }) {
  const qc = useQueryClient()
  const open = useOpenEntity()
  const [picking, setPicking] = useState(false)

  const { data } = useQuery({
    queryKey: linksKey(entityId),
    queryFn: () => unwrap(api.GET("/api/v1/entities/{id}/links", { params: { path: { id: entityId } } })),
  })

  const unlink = useMutation({
    mutationFn: ({ sourceId, targetId, type }: { sourceId: string; targetId: string; type: string }) =>
      unwrap(api.DELETE("/api/v1/relations", { params: { query: { source_id: sourceId, target_id: targetId, type } } })),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: linksKey(entityId) })
      toast.success("Unlinked")
    },
  })

  const relations = data?.relations ?? []
  const backlinks = data?.backlinks ?? []

  return (
    <div className={className}>
      <Section
        title="Links"
        action={
          <Button size="sm" variant="ghost" className="h-7 text-xs text-muted-foreground" onClick={() => setPicking(true)}>
            <Plus className="size-3.5" /> Link item
          </Button>
        }
      >
        {relations.length === 0 ? (
          <p className="text-xs text-muted-foreground">No linked files or items yet.</p>
        ) : (
          <ul className="divide-y rounded-xl border">
            {relations.map((r) => {
              const sourceId = r.direction === "out" ? entityId : r.item.id
              const targetId = r.direction === "out" ? r.item.id : entityId
              return (
                <li key={`${r.relation_type}-${r.direction}-${r.item.id}`} className="group flex items-center gap-2 px-3 py-2 text-sm">
                  <Link2 className="size-3.5 shrink-0 text-muted-foreground" />
                  <button onClick={() => void open(r.item)} className="flex min-w-0 flex-1 items-baseline gap-2 text-left hover:underline">
                    <span className="truncate font-medium">{r.item.title || "Untitled"}</span>
                    <span className="shrink-0 text-xs text-muted-foreground">{typeLabel[r.item.type] ?? r.item.type}</span>
                    {r.label && <span className="truncate text-xs text-muted-foreground">· {r.label}</span>}
                  </button>
                  <button
                    aria-label={`Unlink ${r.item.title}`}
                    title="Unlink"
                    disabled={unlink.isPending}
                    onClick={() => unlink.mutate({ sourceId, targetId, type: r.relation_type })}
                    className="rounded-md p-1 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 hover:bg-accent hover:text-destructive max-md:opacity-100"
                  >
                    <Unlink className="size-3.5" />
                  </button>
                </li>
              )
            })}
          </ul>
        )}
      </Section>

      {backlinks.length > 0 && (
        <Section title="Mentioned in" className="mt-6">
          <ul className="divide-y rounded-xl border">
            {backlinks.map((b) => (
              <li key={b.id} className="flex items-center gap-2 px-3 py-2 text-sm">
                <ArrowUpRight className="size-3.5 shrink-0 text-muted-foreground" />
                <button onClick={() => void open(b)} className="flex min-w-0 flex-1 items-baseline gap-2 text-left hover:underline">
                  <span className="truncate font-medium">{b.title || "Untitled"}</span>
                  <span className="shrink-0 text-xs text-muted-foreground">{typeLabel[b.type] ?? b.type}</span>
                </button>
              </li>
            ))}
          </ul>
        </Section>
      )}

      <LinkPickerDialog open={picking} onOpenChange={setPicking} entityId={entityId} />
    </div>
  )
}

function LinkPickerDialog({ open, onOpenChange, entityId }: { open: boolean; onOpenChange: (v: boolean) => void; entityId: string }) {
  const qc = useQueryClient()
  const [q, setQ] = useState("")
  const [label, setLabel] = useState("")

  const hits = useQuery({
    queryKey: ["link-search", q],
    enabled: open,
    queryFn: async (): Promise<EntitySummary[]> => {
      if (q.trim().length >= 2) {
        return (await unwrap(api.GET("/api/v1/search", { params: { query: { q: q.trim(), limit: 20 } } }))) ?? []
      }
      return (await unwrap(api.GET("/api/v1/entities", { params: { query: { limit: 20 } } }))) ?? []
    },
  })

  const link = useMutation({
    mutationFn: (targetId: string) =>
      unwrap(api.POST("/api/v1/relations", { body: { source_id: entityId, target_id: targetId, label: label.trim() || undefined } })),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: linksKey(entityId) })
      toast.success("Linked")
      setQ("")
      setLabel("")
      onOpenChange(false)
    },
    onError: (e) => toast.error(e instanceof Error ? e.message : "Couldn't link items"),
  })

  const candidates = (hits.data ?? []).filter((it) => it.id !== entityId && it.type !== "folder" && it.type !== "file_folder")

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Link to an item or file</DialogTitle>
        </DialogHeader>
        <div className="space-y-3">
          <div className="relative">
            <Search className="pointer-events-none absolute top-2.5 left-3 size-4 text-muted-foreground" />
            <Input
              autoFocus
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder="Search notes, files, books, movies…"
              className="pl-9"
            />
          </div>
          <Input value={label} onChange={(e) => setLabel(e.target.value)} placeholder="Optional label (e.g. EPUB, receipt)" />
          <div className="max-h-64 divide-y overflow-y-auto rounded-xl border">
            {candidates.length === 0 ? (
              <p className="p-4 text-center text-sm text-muted-foreground">No matching items.</p>
            ) : (
              candidates.map((it) => (
                <button
                  key={it.id}
                  disabled={link.isPending}
                  onClick={() => link.mutate(it.id)}
                  className="flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-sm hover:bg-accent"
                >
                  <span className="truncate font-medium">{it.title || "Untitled"}</span>
                  <span className="shrink-0 text-xs text-muted-foreground">{typeLabel[it.type] ?? it.type}</span>
                </button>
              ))
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
