import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link2, Search, Unlink } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import { searchItems } from "@/api/items"
import type { Entity } from "@/api/schema"
import { listed, Section } from "@/components/page"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { useOpenEntity } from "@/lib/open-entity"
import { lookOf } from "@/lib/type-icon"
import { cn } from "@/lib/utils"

type Linked = { key: string; item: Entity; label?: string; unlink?: () => void }

function Rows({ rows }: { rows: Linked[] }) {
  const open = useOpenEntity()
  return (
    <ul>
      {rows.map(({ key, item, label, unlink }) => {
        const { icon: Icon, name, color } = lookOf(item.type)
        return (
          <li key={key} className={cn(listed, "group pr-1")}>
            <button onClick={() => void open(item)} className="flex min-w-0 flex-1 items-center gap-3 self-stretch text-left text-sm">
              <Icon className="size-4 shrink-0" style={{ color }} />
              <span className="truncate">{item.title || "Untitled"}</span>
              <span className="shrink-0 text-[13px] text-muted-foreground">{label || name}</span>
            </button>
            {unlink && (
              <button
                aria-label={`Unlink ${item.title}`}
                title="Unlink"
                onClick={unlink}
                className="flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-accent hover:text-destructive focus-visible:opacity-100 max-md:size-11 max-md:opacity-100"
              >
                <Unlink className="size-3.5" />
              </button>
            )}
          </li>
        )
      })}
    </ul>
  )
}

export function EntityLinks({ entityId, className }: { entityId: string; className?: string }) {
  const qc = useQueryClient()
  const [picking, setPicking] = useState(false)

  const { data } = useQuery({
    queryKey: [...keys.links, entityId],
    queryFn: () => unwrap(api.GET("/api/v1/entities/{id}/links", { params: { path: { id: entityId } } })),
  })
  if (!data) return null
  const again = () => void qc.invalidateQueries({ queryKey: keys.links })

  const unlink = async (sourceId: string, targetId: string, label?: string) => {
    await unwrap(api.DELETE("/api/v1/relations", { params: { query: { source_id: sourceId, target_id: targetId } } }))
    again()
    toast.success("Unlinked", {
      action: {
        label: "Undo",
        onClick: () =>
          void unwrap(
            api.POST("/api/v1/relations", { body: { source_id: sourceId, target_id: targetId, label: label || undefined } }),
          ).then(again),
      },
    })
  }

  const linked = data.relations.map(({ direction, item, label }) => ({
    key: `${direction}-${item.id}`,
    item,
    label,
    unlink: () => void (direction === "out" ? unlink(entityId, item.id, label) : unlink(item.id, entityId, label)),
  }))
  const mentions = data.backlinks.map((item) => ({ key: item.id, item }))

  const add = (
    <button
      onClick={() => setPicking(true)}
      className="-ml-2 flex h-8 items-center gap-2 rounded-md px-2 text-[13px] text-muted-foreground hover:bg-accent hover:text-foreground max-md:h-11"
    >
      <Link2 className="size-4" /> Link something
    </button>
  )

  return (
    <div className={cn("print:hidden", className)}>
      {linked.length > 0 ? (
        <Section title="Linked" action={add}>
          <Rows rows={linked} />
        </Section>
      ) : (
        add
      )}
      {mentions.length > 0 && (
        <Section title="Mentioned in" className={linked.length > 0 ? "mt-6" : "mt-4"}>
          <Rows rows={mentions} />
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
    queryKey: [...keys.search, "to link", q],
    enabled: open,
    queryFn: () =>
      q.trim().length >= 2 ? searchItems(q.trim()) : unwrap(api.GET("/api/v1/entities", { params: { query: { limit: 20 } } })),
  })

  const link = useMutation({
    mutationFn: (targetId: string) =>
      unwrap(api.POST("/api/v1/relations", { body: { source_id: entityId, target_id: targetId, label: label.trim() || undefined } })),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: keys.links })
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
          <DialogTitle>Link something</DialogTitle>
        </DialogHeader>
        <div className="space-y-3">
          <div className="relative">
            <Search className="pointer-events-none absolute top-2.5 left-3 size-4 text-muted-foreground" />
            <Input
              autoFocus
              value={q}
              onChange={(e) => setQ(e.target.value)}
              aria-label="Search"
              placeholder="Search notes, files, books, movies…"
              className="pl-9"
            />
          </div>
          <Input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            aria-label="Label"
            placeholder="How it belongs, if you like: receipt, recipe…"
          />
          <div className="max-h-72 overflow-y-auto">
            {candidates.length === 0 ? (
              <p className="py-3 text-sm text-muted-foreground">{hits.isFetching ? "Looking…" : "Nothing found."}</p>
            ) : (
              candidates.map((it) => {
                const { icon: Icon, name, color } = lookOf(it.type)
                return (
                  <button
                    key={it.id}
                    disabled={link.isPending}
                    onClick={() => link.mutate(it.id)}
                    className={cn(listed, "mx-0 w-full text-left text-sm")}
                  >
                    <Icon className="size-4 shrink-0" style={{ color }} />
                    <span className="min-w-0 flex-1 truncate">{it.title || "Untitled"}</span>
                    <span className="shrink-0 text-[13px] text-muted-foreground">{name}</span>
                  </button>
                )
              })
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
