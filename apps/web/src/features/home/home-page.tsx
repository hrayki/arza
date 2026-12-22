import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { useQueryClient } from "@tanstack/react-query"
import { format, getYear, isSameDay, isYesterday, parseISO } from "date-fns"
import { CalendarDays, FileText, ListTodo } from "lucide-react"
import { lazy, Suspense, useEffect, type ReactNode } from "react"
import { keys } from "@/api/keys"
import type { ArticleEntity, FileEntity, NoteEntity, PhotoItem, UpNextItem } from "@/api/schema"
import { Masthead, Page, Section } from "@/components/page"
import { Button } from "@/components/ui/button"
import { ZoneNotice } from "@/features/calendar/zone-notice"
import { kindColor, KindIcon } from "@/features/files/kind-icon"
import { useTitleActs } from "@/features/library/acts"
import { coverOf } from "@/features/library/api"
import { Poster, Progress } from "@/features/library/bits"
import { MarkButton, useTold } from "@/features/library/up-next"
import { Thumb } from "@/features/photos/thumb"
import { useCameFrom } from "@/lib/back"
import { useKeptScroll } from "@/lib/kept-scroll"
import { useSteady } from "@/lib/steady"
import { useToday } from "@/lib/today"
import { useMedia } from "@/lib/use-mobile"
import { cn } from "@/lib/utils"
import { ComingSection, DaySection, OverdueSection } from "./day-list"
import { useHome, type ShownHome } from "./home"
import { Welcome } from "./welcome"

const loadTask = () => import("@/features/tasks/tasks-page").then((m) => ({ default: m.TaskDetail }))
const loadEvent = () => import("@/features/calendar/event-dialog").then((m) => ({ default: m.EventDialog }))
const TaskDetail = lazy(loadTask)
const EventDialog = lazy(loadEvent)
const PhotoViewer = lazy(() => import("@/features/photos/viewer").then((m) => ({ default: m.PhotoViewer })))

export function HomePage() {
  const today = useToday()
  const { home, empty, asOf } = useHome()
  const wide = useMedia("(min-width: 1100px)")
  const day = home?.plan.day ?? today
  const scroller = useKeptScroll()
  useEffect(() => void Promise.all([loadTask(), loadEvent()]).catch(() => undefined), [])

  if (empty)
    return (
      <Page className="max-w-3xl">
        <Welcome day={day} />
      </Page>
    )
  return (
    <Page scroller={scroller} className={cn(wide ? "max-w-6xl" : "max-w-2xl")}>
      <Masthead title={format(parseISO(day), "EEEE")} beside={format(parseISO(day), "d MMMM")} actions={<Ways />} />
      <ZoneNotice />
      {asOf !== undefined && <AsOf at={asOf} />}
      {home ? <Shown home={home} wide={wide} /> : <Waiting />}
      {home && <Opened photos={home.on_this_day} />}
    </Page>
  )
}

function Ways() {
  const style = "text-muted-foreground max-md:h-9 max-md:px-2 max-md:text-[15px]"
  return (
    <>
      <Button size="sm" variant="ghost" className={style} asChild>
        <Link to="/calendar">
          <CalendarDays className="max-md:hidden" /> Calendar
        </Link>
      </Button>
      <Button size="sm" variant="ghost" className={cn(style, "-mr-2")} asChild>
        <Link to="/calendar" search={{ tasks: "upcoming" }}>
          <ListTodo className="max-md:hidden" /> Tasks
        </Link>
      </Button>
    </>
  )
}

function AsOf({ at }: { at: number }) {
  const qc = useQueryClient()
  return (
    <p role="status" className="mb-4 text-[13px] text-muted-foreground">
      The server can’t be reached. This is how things were {isSameDay(at, new Date()) ? "at" : format(at, "EEEE") + " at"}{" "}
      {format(at, "HH:mm")}.{" "}
      <button
        className="underline underline-offset-2 hover:text-foreground"
        onClick={() => void qc.refetchQueries({ queryKey: keys.home })}
      >
        Try again
      </button>
    </p>
  )
}

function Waiting() {
  return (
    <div aria-label="Loading" className="animate-in space-y-3 delay-500 duration-300 fade-in fill-mode-both">
      {["w-3/5", "w-2/5", "w-1/2"].map((w) => (
        <div key={w} className={cn("h-5 rounded-md bg-muted", w)} />
      ))}
    </div>
  )
}

function Shown({ home, wide }: { home: ShownHome; wide: boolean }) {
  const { plan } = home
  const day = (
    <>
      <DaySection plan={plan} />
      <OverdueSection late={plan.overdue} today={plan.day} />
      <ComingSection coming={plan.coming} />
    </>
  )
  const media = (
    <>
      <UpNextSection list={home.up_next} />
      <ToReadSection articles={home.to_read} />
    </>
  )
  const notes = <NotesSection notes={home.notes} />
  const files = <FilesSection files={home.files} />
  const beside = wide && home.up_next.length + home.to_read.length + home.files.length > 0
  return (
    <>
      {beside ? (
        <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,23rem)] gap-x-14">
          <div>
            {day}
            {notes}
          </div>
          <div>
            {media}
            {files}
          </div>
        </div>
      ) : (
        <div>
          {day}
          {media}
          {notes}
          {files}
        </div>
      )}
      <OnThisDaySection photos={home.on_this_day} year={getYear(parseISO(plan.day))} />
    </>
  )
}

function UpNextSection({ list }: { list: UpNextItem[] }) {
  const steady = useSteady(list, (u) => u.item.id)
  if (list.length === 0) return null
  return (
    <Section title="Up next" to="/library">
      <ul className="space-y-1">
        {steady.map((u) => (
          <UpNextRow key={u.item.id} u={u} />
        ))}
      </ul>
    </Section>
  )
}

function UpNextRow({ u }: { u: UpNextItem }) {
  const { name, about, done, total, mark } = useTold(u)
  return (
    <li className="flex items-center gap-3.5 py-1.5">
      <Link to="/library/$id" params={{ id: u.item.id }} className="w-11 shrink-0" tabIndex={-1} aria-hidden>
        <Poster src={coverOf(u.item)} title={u.item.title} kind={u.item.type} />
      </Link>
      <div className="min-w-0 flex-1">
        <div className="line-clamp-2 text-[15px] leading-5 font-medium">{name}</div>
        <div className="mt-0.5 truncate text-[13px] leading-5 text-muted-foreground">{about}</div>
        {total > 0 && <Progress done={done} total={total} className="mt-1.5 [&>div]:bg-(--indigo)/70" />}
      </div>
      {mark && <MarkButton label={mark.label} done={mark.done} onClick={mark.run} />}
    </li>
  )
}

function ToReadSection({ articles }: { articles: ArticleEntity[] }) {
  const { finish } = useTitleActs()
  if (articles.length === 0) return null
  return (
    <Section title="To read" to="/library/articles">
      <ul>
        {articles.map((article) => {
          const { site, reading_minutes: minutes } = article.metadata
          const begun = article.properties.status === "in_progress" && "Reading"
          return (
            <li key={article.id} className="flex items-center gap-3.5 py-1.5">
              <Link to="/library/$id/read" params={{ id: article.id }} className="group/article min-w-0 flex-1">
                <span className="line-clamp-2 text-[15px] leading-5 font-medium group-hover/article:underline">
                  {article.title || "Untitled"}
                </span>
                <span className="mt-0.5 block truncate text-[13px] leading-5 text-muted-foreground">
                  {[begun, site, minutes && `${minutes} min`].filter(Boolean).join(" · ")}
                </span>
              </Link>
              <MarkButton label={`Mark ${article.title} read`} onClick={() => finish(article)} />
            </li>
          )
        })}
      </ul>
    </Section>
  )
}

function dayOf(iso: string) {
  const at = parseISO(iso)
  if (isSameDay(at, new Date())) return format(at, "HH:mm")
  if (isYesterday(at)) return "Yesterday"
  return format(at, getYear(at) === getYear(new Date()) ? "d MMM" : "d MMM yyyy")
}

const listed = "-mx-2 flex min-h-9 items-center gap-3 rounded-md px-2 hover:bg-accent/50 max-md:min-h-11"

function Listed({ icon, title, at }: { icon: ReactNode; title: string; at: string }) {
  return (
    <>
      {icon}
      <span className="min-w-0 flex-1 truncate text-[15px]">{title || "Untitled"}</span>
      <span className="shrink-0 text-[13px] text-muted-foreground tabular-nums">{dayOf(at)}</span>
    </>
  )
}

function NotesSection({ notes }: { notes: NoteEntity[] }) {
  if (notes.length === 0) return null
  return (
    <Section title="Notes" to="/notes">
      {notes.map((note) => (
        <Link key={note.id} to="/notes/$noteId" params={{ noteId: note.id }} className={listed}>
          <Listed
            icon={<FileText className="size-4 shrink-0 text-(--chart-3)" strokeWidth={1.7} />}
            title={note.title}
            at={note.updated_at}
          />
        </Link>
      ))}
    </Section>
  )
}

function FilesSection({ files }: { files: FileEntity[] }) {
  if (files.length === 0) return null
  return (
    <Section title="Files" to="/files">
      {files.map((file) => {
        const { kind = "other" } = file.metadata
        return (
          <Link key={file.id} to="/files/$id" params={{ id: file.id }} className={listed}>
            <Listed
              icon={
                <span style={{ color: kindColor[kind] }}>
                  <KindIcon kind={kind} className="size-4 shrink-0" />
                </span>
              }
              title={file.title}
              at={file.created_at}
            />
          </Link>
        )
      })}
    </Section>
  )
}

const shape = ({ width = 1, height = 1 }: PhotoItem) => Math.min(2, Math.max(0.6, width / height || 1))

function byYear(photos: PhotoItem[]) {
  const years: { taken: number; photos: PhotoItem[] }[] = []
  for (const p of photos) {
    const taken = getYear(parseISO(p.taken_at))
    if (years.at(-1)?.taken !== taken) years.push({ taken, photos: [] })
    years.at(-1)?.photos.push(p)
  }
  return years
}

function OnThisDaySection({ photos, year }: { photos: PhotoItem[]; year: number }) {
  if (photos.length === 0) return null
  return (
    <Section title="On this day" to="/photos">
      <div className="flex gap-5 overflow-x-auto pb-2 max-md:-mx-4 max-md:px-4">
        {byYear(photos).map(({ taken, photos: ofYear }) => (
          <div key={taken} className="shrink-0">
            <p className="mb-1.5 text-[13px] text-muted-foreground">{year - taken === 1 ? "A year ago" : `${year - taken} years ago`}</p>
            <div className="flex gap-1.5">
              {ofYear.map((p) => (
                <Link
                  key={p.id}
                  to="/"
                  search={{ photo: p.id }}
                  aria-label={p.title}
                  className="block h-36 overflow-hidden rounded-[3px] max-md:h-28"
                  style={{ aspectRatio: shape(p) }}
                >
                  <Thumb photo={p} className="size-full object-cover" />
                </Link>
              ))}
            </div>
          </div>
        ))}
      </div>
    </Section>
  )
}

function Opened({ photos }: { photos: PhotoItem[] }) {
  const { task, event, photo } = useSearch({ from: "/app/" })
  const navigate = useNavigate({ from: "/" })
  const from = useCameFrom()
  const close = () => {
    if (from && new URL(from.href, window.location.origin).pathname === "/") from.go()
    else void navigate({ search: {}, replace: true })
  }
  const at = photos.findIndex((p) => p.id === photo)
  return (
    <Suspense>
      {task && <TaskDetail key={task} id={task} onClose={close} />}
      {event && <EventDialog target={{ kind: "edit", id: event }} onClose={close} />}
      {at >= 0 && (
        <PhotoViewer
          photos={photos}
          index={at}
          onIndex={(i) => void navigate({ search: { photo: photos[i].id }, replace: true })}
          onClose={close}
        />
      )}
    </Suspense>
  )
}
