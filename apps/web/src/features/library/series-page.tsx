import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { ArrowDown, ArrowUp, GripVertical, ListOrdered, MoreHorizontal, Plus, Trash2, X } from "lucide-react"
import { useMemo, useState } from "react"
import { ApiError } from "@/api/client"
import { useUpdateEntity } from "@/api/hooks"
import type { SeriesEntry, SeriesView } from "@/api/schema"
import { BackLink, BarButton, barButton, listed, Page, TopBar } from "@/components/page"
import { mediaDoors, useBelongsTo } from "@/components/places"
import { Missing } from "@/components/route-error"
import { TitleField } from "@/components/saving"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { useDocumentTitle } from "@/lib/document-title"
import { useRemove } from "@/lib/remove"
import { cn, plural } from "@/lib/utils"
import { coverOf, useLibrary } from "./api"
import { Poster, Progress, Standing } from "./bits"
import { kindInfo } from "./kinds"
import { useSeriesDetail, useSetSeriesItems } from "./series-api"

export function SeriesPage() {
  const { id } = useParams({ from: "/app/library/series/$id" })
  const { data, error } = useSeriesDetail(id)
  useDocumentTitle(data?.series.title)
  const bar = <TopBar back={<BackLink to="/library" label="Media" />} />
  if (error instanceof ApiError && error.status === 404)
    return (
      <Page bar={bar}>
        <Missing what="series" to="/library" place="Media" />
      </Page>
    )
  if (!data) return <Page bar={bar}>{null}</Page>
  return <Series key={data.series.id} detail={data} />
}

const entriesOf = (detail: SeriesView): SeriesEntry[] => detail.items.map((x, i) => ({ id: x.item.id, label: x.label, position: i + 1 }))

const numbered = (entries: SeriesEntry[]) => entries.map((x, i) => ({ ...x, position: i + 1 }))

function Series({ detail }: { detail: SeriesView }) {
  const remove = useRemove()
  const navigate = useNavigate()
  const setItems = useSetSeriesItems()
  const info = kindInfo(detail.kind)
  const [arranging, setArranging] = useState(false)
  const [adding, setAdding] = useState(false)
  useBelongsTo(info.path)
  const save = (items: SeriesEntry[]) => setItems.mutate({ id: detail.series.id, items: numbered(items) })

  const bar = (
    <TopBar back={<BackLink to={info.path} label={mediaDoors.find((d) => d.to === info.path)?.label ?? info.plural} />}>
      <BarButton icon={<Plus />} label={`Add ${info.noun}`} onClick={() => setAdding(true)} />
      {detail.total > 0 && !arranging && <BarButton icon={<ListOrdered />} label="Rearrange" onClick={() => setArranging(true)} />}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button className={barButton} title="More" aria-label="More">
            <MoreHorizontal />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem variant="destructive" onSelect={() => void remove(detail.series, () => void navigate({ to: info.path }))}>
            <Trash2 />
            Delete
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </TopBar>
  )

  return (
    <Page bar={bar} className="max-w-5xl md:mx-auto">
      <header className="mb-8 max-md:mb-6">
        <TitleField item={detail.series} required className="font-serif text-[32px] leading-[1.25] font-medium tracking-tight" />
        <div className="mt-1 flex items-center gap-3 text-[15px] text-muted-foreground">
          {plural(detail.total, info.noun)}
          {detail.total > 0 && (
            <>
              <Progress done={detail.done} total={detail.total} className="w-32" />
              {detail.done === detail.total ? `all ${info.doneVerb.toLowerCase()}` : `${detail.done} ${info.doneVerb.toLowerCase()}`}
            </>
          )}
        </div>
      </header>

      {arranging ? (
        <Arrange detail={detail} busy={setItems.isPending} onSave={save} onDone={() => setArranging(false)} />
      ) : (
        <Volumes detail={detail} />
      )}
      {detail.items.length === 0 && (
        <div className="text-[15px] text-muted-foreground">
          <p>Nothing in it yet. Put the {info.plural.toLowerCase()} that belong together here, in their order.</p>
          <Button className="mt-4" onClick={() => setAdding(true)}>
            <Plus className="size-4" /> Add {info.noun}
          </Button>
        </div>
      )}

      {adding && (
        <AddDialog
          detail={detail}
          onAdd={(id) => {
            save([...entriesOf(detail), { id, position: 0 }])
            setAdding(false)
          }}
          onClose={() => setAdding(false)}
        />
      )}
    </Page>
  )
}

const finished = (status?: string) => status === "done" || status === "dropped"

function Volumes({ detail }: { detail: SeriesView }) {
  const next =
    detail.items.find(({ item }) => item.properties.status === "in_progress") ??
    detail.items.find(({ item }) => !finished(item.properties.status))
  return (
    <ol className="grid grid-cols-[repeat(auto-fill,minmax(136px,1fr))] gap-x-5 gap-y-7 max-md:grid-cols-3 max-md:gap-x-3 max-md:gap-y-5">
      {detail.items.map((entry, i) => {
        const { item, label } = entry
        const { status } = item.properties
        return (
          <li key={item.id}>
            <Link to="/library/$id" params={{ id: item.id }} className="group block">
              <span className="flex aspect-2/3 items-end">
                <Poster
                  src={coverOf(item)}
                  title={item.title}
                  kind={item.type}
                  className={cn(
                    "w-full shadow-sm transition-transform group-hover:-translate-y-0.5 group-hover:shadow-md",
                    entry === next && detail.done > 0 && "ring-2 ring-foreground ring-offset-2 ring-offset-background",
                  )}
                />
              </span>
              <span className="mt-2.5 block text-[14px] leading-5 font-medium group-hover:underline">
                <span className="mr-1.5 font-normal text-muted-foreground tabular-nums">{label?.trim() || i + 1}</span>
                {item.title}
              </span>
              <span className="mt-0.5 flex items-center gap-1.5 text-[13px] text-muted-foreground">
                <Standing status={status} type={item.type} year={item.metadata.year} />
              </span>
            </Link>
          </li>
        )
      })}
    </ol>
  )
}

function Arrange({
  detail,
  busy,
  onSave,
  onDone,
}: {
  detail: SeriesView
  busy: boolean
  onSave: (items: SeriesEntry[]) => void
  onDone: () => void
}) {
  const update = useUpdateEntity()
  const info = kindInfo(detail.kind)
  const entries = entriesOf(detail)
  const [held, setHeld] = useState<number>()
  const [over, setOver] = useState<number>()
  const move = (from: number, to: number) => {
    if (to < 0 || to >= entries.length || from === to) return
    const next = [...entries]
    const [picked] = next.splice(from, 1)
    next.splice(to, 0, picked)
    onSave(next)
  }
  const letGo = () => {
    setHeld(undefined)
    setOver(undefined)
  }
  const small =
    "flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-30 max-md:size-11"

  return (
    <div className="max-w-2xl">
      <ul className="divide-y border-y">
        {detail.items.map(({ item, label }, i) => (
          <li
            key={item.id}
            draggable
            onDragStart={(e) => {
              e.dataTransfer.setData("text/plain", item.title)
              setHeld(i)
            }}
            onDragOver={(e) => {
              if (held === undefined) return
              e.preventDefault()
              setOver(i)
            }}
            onDrop={(e) => {
              e.preventDefault()
              if (held !== undefined) move(held, i)
              letGo()
            }}
            onDragEnd={letGo}
            className={cn("flex items-center gap-3 py-2", over === i && held !== i && "bg-accent", held === i && "opacity-50")}
          >
            <GripVertical className="size-4 shrink-0 cursor-grab text-muted-foreground max-md:hidden" />
            <Poster src={coverOf(item)} title={item.title} kind={item.type} className="w-9 shrink-0" />
            <span className="min-w-0 flex-1 text-[15px] leading-5">{item.title}</span>
            <Input
              key={label}
              defaultValue={label ?? ""}
              placeholder={String(i + 1)}
              aria-label={`Number of ${item.title}`}
              title="Its number, or what the series calls it"
              onBlur={(e) => {
                const to = e.target.value.trim()
                if (to !== (label ?? "")) onSave(entries.map((x, at) => (at === i ? { ...x, label: to } : x)))
              }}
              className="w-20 shrink-0"
            />
            <span className="flex shrink-0">
              <button disabled={i === 0 || busy} onClick={() => move(i, i - 1)} aria-label={`Move ${item.title} up`} className={small}>
                <ArrowUp className="size-4" />
              </button>
              <button
                disabled={i === entries.length - 1 || busy}
                onClick={() => move(i, i + 1)}
                aria-label={`Move ${item.title} down`}
                className={small}
              >
                <ArrowDown className="size-4" />
              </button>
              <button
                disabled={busy}
                onClick={() => onSave(entries.filter((_, at) => at !== i))}
                aria-label={`Take ${item.title} out of the series`}
                title="Take out of the series"
                className={small}
              >
                <X className="size-4" />
              </button>
            </span>
          </li>
        ))}
      </ul>
      <label className="mt-6 flex items-center justify-between gap-4 text-[15px]">
        <span>
          Show as one stack on the shelf
          <span className="block text-[13px] text-muted-foreground">One card for the series, not one for each {info.noun}.</span>
        </span>
        <Switch
          checked={detail.collapse}
          onCheckedChange={(collapse) => update.mutate({ id: detail.series.id, properties: { collapse } })}
        />
      </label>
      <Button className="mt-6" onClick={onDone}>
        Done
      </Button>
    </div>
  )
}

function AddDialog({ detail, onAdd, onClose }: { detail: SeriesView; onAdd: (id: string) => void; onClose: () => void }) {
  const info = kindInfo(detail.kind)
  const { data: kept = [] } = useLibrary(detail.kind)
  const [words, setWords] = useState("")
  const available = useMemo(() => {
    const members = new Set(detail.items.map((x) => x.item.id))
    const looked = words.trim().toLowerCase()
    return kept.filter((c) => !members.has(c.id) && c.title.toLowerCase().includes(looked))
  }, [detail, kept, words])
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>
            Add {info.noun} to {detail.series.title}
          </DialogTitle>
        </DialogHeader>
        <Input
          value={words}
          onChange={(e) => setWords(e.target.value)}
          aria-label={`Find a ${info.noun}`}
          placeholder={`Find one of your ${info.plural.toLowerCase()}`}
          autoFocus
        />
        <div className="max-h-80 overflow-y-auto px-2">
          {available.length === 0 ? (
            <p className="py-3 text-sm text-muted-foreground">
              No other {info.plural.toLowerCase()} {words ? "like that " : ""}in your library.
            </p>
          ) : (
            available.slice(0, 100).map((c) => (
              <button key={c.id} onClick={() => onAdd(c.id)} className={cn(listed, "w-[calc(100%+1rem)] py-1 text-left")}>
                <Poster src={coverOf(c)} title={c.title} kind={c.type} className="w-8 shrink-0" />
                <span className="min-w-0 flex-1 truncate text-[15px]">{c.title}</span>
                <span className="shrink-0 text-[13px] text-muted-foreground tabular-nums">{c.metadata.year}</span>
              </button>
            ))
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
