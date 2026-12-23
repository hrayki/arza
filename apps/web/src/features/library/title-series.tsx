import { Link } from "@tanstack/react-router"
import { Plus } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import type { ItemSeriesContext, SeriesView, TitleEntity } from "@/api/schema"
import { listed, Section } from "@/components/page"
import { Sideways } from "@/components/sideways"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { cn, plural } from "@/lib/utils"
import { coverOf, useLibrary } from "./api"
import { Poster } from "./bits"
import { CreateSeriesDialog } from "./create-series"
import { kindInfo } from "./kinds"
import { useEntitySeries, useSeriesList, useSetSeriesItems } from "./series-api"

type InSeries = Exclude<TitleEntity, { type: "article" }>

const numbered = (label: string | undefined, index: number) => label?.trim() || String(index + 1)

const intoView = (el: HTMLElement | null) => {
  const row = el?.parentElement
  if (el && row) row.scrollLeft = el.offsetLeft - (row.clientWidth - el.clientWidth) / 2
}

function Strip({ of: m, current }: { of: ItemSeriesContext; current: string }) {
  const { doneVerb } = kindInfo(m.kind)
  return (
    <Section
      title={m.series.title}
      to="/library/series/$id"
      params={{ id: m.series.id }}
      note={`${m.done} of ${m.total} ${doneVerb.toLowerCase()}`}
    >
      <Sideways className="relative -mx-1 gap-3 px-1 pt-1 pb-2">
        {m.items.map(({ item, label }, i) => (
          <Link
            key={item.id}
            ref={item.id === current ? intoView : undefined}
            to="/library/$id"
            params={{ id: item.id }}
            aria-current={item.id === current ? "page" : undefined}
            className="group w-22 shrink-0"
          >
            <Poster
              src={coverOf(item)}
              title={item.title}
              kind={item.type}
              className={cn(item.id === current && "ring-2 ring-foreground ring-offset-2 ring-offset-background")}
            />
            <span className="mt-2 line-clamp-2 text-[13px] leading-4 group-hover:underline">
              <span className="mr-1 text-muted-foreground tabular-nums">{numbered(label, i)}</span>
              {item.title}
            </span>
          </Link>
        ))}
      </Sideways>
    </Section>
  )
}

export function InSeries({ entity }: { entity: InSeries }) {
  const { data: memberships } = useEntitySeries(entity.id)
  const { data: items = [] } = useLibrary(entity.type)
  const [making, setMaking] = useState(false)
  if (!memberships) return null
  const { series: name, series_id: catalogId } = entity.metadata
  const others = catalogId ? items.filter((it) => it.id !== entity.id && it.metadata.series_id === catalogId).length : 0
  return (
    <>
      {memberships.map((m) => (
        <Strip key={m.series.id} of={m} current={entity.id} />
      ))}
      {memberships.length === 0 && name && others > 0 && (
        <p className="mt-8 flex flex-wrap items-center gap-x-3 gap-y-2 text-[15px] text-muted-foreground">
          Part of {name}, like {plural(others, `other ${kindInfo(entity.type).noun}`)} you have.
          <Button size="sm" variant="outline" onClick={() => setMaking(true)}>
            Make it a series
          </Button>
        </p>
      )}
      {making && (
        <CreateSeriesDialog onClose={() => setMaking(false)} defaultKind={entity.type} initialTitle={name} initialItemId={entity.id} />
      )}
    </>
  )
}

export function AddToSeries({ entity, onClose }: { entity: InSeries; onClose: () => void }) {
  const { data: memberships = [] } = useEntitySeries(entity.id)
  const { data: every = [] } = useSeriesList(entity.type)
  const setItems = useSetSeriesItems()
  const [making, setMaking] = useState(false)
  const mine = new Set(memberships.map((m) => m.series.id))
  const joinable = every.filter((s) => !mine.has(s.series.id))
  const name = entity.metadata.series ?? ""

  const join = (to: SeriesView) => {
    const members = to.items.map((x, i) => ({ id: x.item.id, position: x.position || i + 1, label: x.label }))
    const last = Math.max(0, ...members.map((m) => m.position))
    const items = [...members, { id: entity.id, position: last + 1 }]
    void setItems.mutateAsync({ id: to.series.id, items }, { onSuccess: onClose }).then(
      () => toast.success(`Added to “${to.series.title}”`),
      () => undefined,
    )
  }

  if (making) return <CreateSeriesDialog onClose={onClose} defaultKind={entity.type} initialTitle={name} initialItemId={entity.id} />
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>Add to a series</DialogTitle>
        </DialogHeader>
        {joinable.length > 0 && (
          <div className="max-h-80 overflow-y-auto px-2">
            {joinable.map((s) => (
              <button
                key={s.series.id}
                disabled={setItems.isPending}
                onClick={() => join(s)}
                className={cn(listed, "w-[calc(100%+1rem)] text-left text-[15px]")}
              >
                <span className="min-w-0 flex-1 truncate">{s.series.title}</span>
                <span className="shrink-0 text-[13px] text-muted-foreground tabular-nums">{s.total}</span>
              </button>
            ))}
          </div>
        )}
        <Button variant={joinable.length ? "outline" : "default"} onClick={() => setMaking(true)}>
          <Plus className="size-4" /> {name ? `New series “${name}”` : "New series"}
        </Button>
      </DialogContent>
    </Dialog>
  )
}
