import { parseISO } from "date-fns"
import { FolderInput, Heart, Trash2, X } from "lucide-react"
import { useCallback, useEffect, useEffectEvent, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react"
import type { PhotoItem, PhotoMonth } from "@/api/schema"
import { SectionTitle } from "@/components/page"
import { Button } from "@/components/ui/button"
import { usePlaceInScroller } from "@/components/virtual"
import { dayAndMonth, dayInWords, daysInWords, monthName, weekdayAndDay } from "@/lib/dates"
import { useKey } from "@/lib/use-key"
import { useIsMobile } from "@/lib/use-mobile"
import { cn, counted, plural } from "@/lib/utils"
import { dayTaken, useFavouritePhotos, useMonthsOfPhotos, useTakenAt, usePhotoMonths, useTrashPhotos, type PhotoView } from "./api"
import { MoveToAlbum } from "./move-menu"
import { PhotoTile } from "./photo-tile"
import { Scrubber } from "./scrubber"
import { anchorAt, layTimeline, lineAt, placeOf, type Anchor, type Line, type Timeline } from "./timeline"
import { PhotoViewer } from "./viewer"

const overscan = 900
const step = 300

function useWindow(scroller: HTMLElement | null, above: number) {
  const [seen, setSeen] = useState({ from: 0, to: 2000 })
  const look = useCallback(() => {
    if (!scroller) return
    const top = scroller.scrollTop - above
    const from = Math.floor((top - overscan) / step) * step
    const to = Math.ceil((top + scroller.clientHeight + overscan) / step) * step
    setSeen((was) => (was.from === from && was.to === to ? was : { from, to }))
  }, [scroller, above])
  useLayoutEffect(() => {
    if (!scroller) return
    look()
    scroller.addEventListener("scroll", look, { passive: true })
    const watch = new ResizeObserver(look)
    watch.observe(scroller)
    return () => {
      scroller.removeEventListener("scroll", look)
      watch.disconnect()
    }
  }, [scroller, look])
  return seen
}

function useStaysInPlace(timeline: Timeline, scroller: HTMLElement | null, above: number) {
  const anchor = useRef<Anchor>(undefined)
  const drawn = useRef(timeline)
  const inside = useRef(above)
  useLayoutEffect(() => {
    if (!scroller) return
    const y = scroller.scrollTop - inside.current
    if (drawn.current !== timeline && y > 0 && anchor.current) {
      const place = placeOf(timeline, anchor.current)
      if (place !== undefined && Math.abs(place - y) >= 1) scroller.scrollTop = place + above
    }
    drawn.current = timeline
    inside.current = above
    const remember = () => (anchor.current = anchorAt(drawn.current, scroller.scrollTop - inside.current))
    remember()
    scroller.addEventListener("scroll", remember, { passive: true })
    return () => scroller.removeEventListener("scroll", remember)
  }, [timeline, scroller, above])
}

function useSelection() {
  const [chosen, setChosen] = useState<ReadonlyMap<string, PhotoItem> | null>(null)
  return {
    chosen,
    start: (photos: PhotoItem[] = []) => setChosen(new Map(photos.map((p) => [p.id, p]))),
    stop: () => setChosen(null),
    toggle: (photos: PhotoItem[]) =>
      setChosen((was) => {
        const now = new Map(was)
        const all = photos.every((p) => now.has(p.id))
        for (const p of photos)
          if (all) now.delete(p.id)
          else now.set(p.id, p)
        return now
      }),
  }
}

const noPhotos: PhotoItem[] = []

export function PhotoTimeline({ view, empty }: { view: PhotoView; empty: ReactNode }) {
  const phone = useIsMobile()
  const { data: months, isLoading } = usePhotoMonths(view)
  const { box, scroller, above, width } = usePlaceInScroller()
  const seen = useWindow(scroller, above)
  const [open, setOpen] = useState<{ id: string; month: string }>()
  const { chosen, ...select } = useSelection()
  const [asked, setAsked] = useState<string[]>([])
  const [near, setNear] = useState<Set<string>>(() => new Set())
  const loaded = useMonthsOfPhotos(view, asked, near)

  const takenAt = useTakenAt()
  const together = useMemo(() => isSparse(months) && gathered(months, loaded, takenAt), [months, loaded, takenAt])
  const timeline = useMemo(
    () =>
      layTimeline(
        width ? (together ? together.months : (months ?? [])) : [],
        together ? together.photos : loaded,
        {
          width,
          gap: 4,
          wanted: phone ? 118 : 190,
          heading: phone ? 52 : 60,
          label: 28,
        },
        (photo) => dayTaken(takenAt(photo)),
      ),
    [months, loaded, together, width, phone, takenAt],
  )
  const photosOf = (month: string) => (together ? together.photos : loaded).get(month) ?? noPhotos
  useStaysInPlace(timeline, scroller, above)

  const { lines } = timeline
  const from = lineAt(lines, seen.from)
  const to = lineAt(lines, seen.to)
  const shown = lines.slice(from, to + 1)

  const order = useMemo(() => timeline.months.map((m) => m.month), [timeline])
  const at = open ? monthAt(order, open.month) : -1
  const wanted = isSparse(months)
    ? months.map((m) => m.month).join()
    : [...new Set([...shown.map((l) => l.month), ...(at >= 0 ? order.slice(Math.max(0, at - 1), at + 2) : [])])].sort().join()
  useEffect(() => {
    const now = wanted ? wanted.split(",") : []
    setNear(new Set(now))
    setAsked((was) => (now.every((m) => was.includes(m)) ? was : [...new Set([...was, ...now])]))
  }, [wanted])

  const around = useMemo(() => {
    const photos = together ? together.photos : loaded
    return at < 0 ? noPhotos : order.slice(Math.max(0, at - 1), at + 2).flatMap((m) => photos.get(m) ?? [])
  }, [order, at, loaded, together])

  useKey((e) => {
    if (e.key === "Escape" && chosen) select.stop()
  })

  const show = (photo: PhotoItem, month: string) => setOpen({ id: photo.id, month })
  const seenLast = useEffectEvent((id: string) => {
    const row = lines.find((l) => l.is === "row" && l.cells.some((c) => c.photo.id === id))
    if (!row || !scroller) return
    const top = row.top + above
    if (top < scroller.scrollTop || top + row.height > scroller.scrollTop + scroller.clientHeight)
      scroller.scrollTop = top - scroller.clientHeight / 3
  })
  const last = useRef<string>(undefined)
  useEffect(() => {
    if (!open && last.current) seenLast(last.current)
    last.current = open?.id
  }, [open])
  const none = months?.length === 0
  useEffect(() => {
    if (none) setOpen(undefined)
  }, [none])

  if (none) return <>{empty}</>
  const waits = isLoading || (isSparse(months) && !together)
  const draw = (line: Line) => {
    switch (line.is) {
      case "month": {
        const its = photosOf(line.month)
        return (
          <SectionTitle
            className="mb-0 pt-5 max-md:pt-3.5"
            note={counted(line.count)}
            action={
              chosen ? (
                <Button size="sm" variant="ghost" disabled={!its.length} onClick={() => select.toggle(its)}>
                  {its.length > 0 && its.every((p) => chosen.has(p.id)) ? "None" : "All"}
                </Button>
              ) : (
                line.top === 0 && (
                  <Button size="sm" variant="ghost" className="-mr-2" onClick={() => select.start()}>
                    Select
                  </Button>
                )
              )
            }
          >
            {together ? together.when : monthName(line.month)}
          </SectionTitle>
        )
      }
      case "waiting":
        return <div className="h-[calc(100%-4px)] rounded-[3px] bg-muted/60" />
      case "row":
        return line.cells.map(({ photo, left, width: across, begins }) => (
          <div key={photo.id} className="absolute bottom-1" style={{ left, width: across, top: line.labelled ? 28 : 0 }}>
            {begins && (
              <DayLabel
                day={begins}
                wide={across > 150}
                alone={!!together}
                onChoose={chosen ? () => select.toggle(photosOf(line.month).filter((p) => dayTaken(takenAt(p)) === begins)) : undefined}
              />
            )}
            <PhotoTile
              photo={photo}
              chosen={chosen ? chosen.has(photo.id) : undefined}
              onOpen={() => show(photo, line.month)}
              onChoose={() => (chosen ? select.toggle([photo]) : select.start([photo]))}
            />
          </div>
        ))
    }
  }

  return (
    <div className="relative [overflow-anchor:none]">
      {!together && <Scrubber timeline={timeline} scroller={scroller} above={above} />}
      <div ref={box} className="relative" style={{ height: timeline.height }}>
        {!waits &&
          shown.map((line) => (
            <div key={line.key} className="absolute inset-x-0" style={{ top: line.top, height: line.height }}>
              {draw(line)}
            </div>
          ))}
      </div>
      {chosen && <Chosen photos={[...chosen.values()]} album={view.album_id} loose={view.loose} onDone={select.stop} />}
      {open && (
        <PhotoViewer
          photos={around}
          id={open.id}
          onShow={(photo) => {
            const month = order.find((m) => photosOf(m).includes(photo))
            if (month) show(photo, month)
          }}
          onClose={() => setOpen(undefined)}
        />
      )}
    </div>
  )
}

function monthAt(newestFirst: string[], month: string) {
  const at = newestFirst.indexOf(month)
  if (at >= 0) return at
  const after = newestFirst.findIndex((m) => m < month)
  return after < 0 ? newestFirst.length - 1 : after
}

const few = 80
const scattered = 8

const isSparse = (months?: PhotoMonth[]): months is PhotoMonth[] => {
  const all = months?.reduce((n, m) => n + m.count, 0) ?? 0
  return !!months && months.length > 1 && all <= few && all / months.length < scattered
}

function gathered(months: PhotoMonth[], loaded: Map<string, PhotoItem[]>, takenAt: (photo: PhotoItem) => string) {
  if (!months.every((m) => loaded.has(m.month))) return undefined
  const all = months.flatMap((m) => loaded.get(m.month) ?? [])
  if (!all.length) return undefined
  const [first, last] = [parseISO(takenAt(all[all.length - 1])), parseISO(takenAt(all[0]))]
  return { months: [{ month: "together", count: all.length }], photos: new Map([["together", all]]), when: daysInWords(first, last) }
}

function DayLabel({ day, wide, alone, onChoose }: { day: string; wide: boolean; alone: boolean; onChoose?: () => void }) {
  const says = wide ? dayInWords(day) : alone ? dayAndMonth(day) : weekdayAndDay(day)
  const style = "absolute -top-7 left-0 flex h-7 max-w-full items-center truncate text-[13px] whitespace-nowrap text-muted-foreground"
  return onChoose ? (
    <button onClick={onChoose} title="Select the whole day" className={cn(style, "underline underline-offset-2 hover:text-foreground")}>
      {says}
    </button>
  ) : (
    <h3 className={style}>{says}</h3>
  )
}

function Chosen({ photos, album, loose, onDone }: { photos: PhotoItem[]; album?: string; loose?: boolean; onDone: () => void }) {
  const favourite = useFavouritePhotos()
  const trash = useTrashPhotos()
  const loved = photos.length > 0 && photos.every((p) => p.favourite)
  const none = photos.length === 0
  return (
    <div
      role="toolbar"
      aria-label="Selected photos"
      className="sticky bottom-4 z-20 mx-auto mt-4 flex w-fit max-w-full items-center gap-1 rounded-xl border bg-popover p-1.5 pl-4 shadow-lg"
    >
      <span role="status" className="mr-2 text-[14px] whitespace-nowrap tabular-nums">
        {none ? "Pick photos" : `${counted(photos.length)} selected`}
      </span>
      <MoveToAlbum
        ids={photos.map((p) => p.id)}
        current={loose ? null : album}
        onMoved={onDone}
        trigger={
          <Button size="sm" variant="ghost" disabled={none} title="Move to an album">
            <FolderInput className="size-4" /> <span className="max-md:sr-only">Move to an album</span>
          </Button>
        }
      />
      <Button
        size="sm"
        variant="ghost"
        disabled={none || favourite.isPending}
        title={loved ? "Remove from favourites" : "Favourite"}
        onClick={() => favourite.mutate({ ids: photos.map((p) => p.id), favourite: !loved }, { onSuccess: onDone })}
      >
        <Heart className={cn("size-4", loved && "fill-current text-(--rubric)")} />
        <span className="max-md:sr-only">{loved ? "Not a favourite" : "Favourite"}</span>
      </Button>
      <Button
        size="sm"
        variant="ghost"
        disabled={none || trash.isPending}
        title={`Delete ${plural(photos.length, "photo")}`}
        className="hover:text-destructive"
        onClick={() => trash.mutate(photos, { onSuccess: onDone })}
      >
        <Trash2 className="size-4" /> <span className="max-md:sr-only">Delete</span>
      </Button>
      <Button size="sm" variant="ghost" aria-label="Stop selecting" title="Stop selecting" onClick={onDone}>
        <X className="size-4" />
      </Button>
    </div>
  )
}
