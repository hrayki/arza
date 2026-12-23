import { Link } from "@tanstack/react-router"
import { lazy, Suspense } from "react"
import { useDay } from "@/api/hooks"
import type { Entity } from "@/api/schema"
import { Section } from "@/components/page"
import { useActedSchedule } from "@/features/home/acting"
import { linesOf } from "@/features/home/day"
import { coverOf } from "@/features/library/api"
import { Poster } from "@/features/library/bits"
import { KINDS } from "@/features/library/kinds"
import { NoteLines } from "@/features/notes/note-cards"
import { PhotoStrip } from "@/features/photos/strip"
import { QuickAdd } from "@/features/tasks/quick-add-field"
import { dayName } from "@/lib/dates"
import { useMinute, useToday } from "@/lib/today"
import { plural } from "@/lib/utils"
import { deviceZone } from "@/lib/zone"
import { DayRow } from "./rows"

const PhotoViewer = lazy(() => import("@/features/photos/viewer").then((m) => ({ default: m.PhotoViewer })))

const said = (day: string) => dayName(day).replace(/^(To|Yes)/, (start) => start.toLowerCase())

export function DayView({ day, photo, onPhoto }: { day: string; photo?: string; onPhoto: (id?: string) => void }) {
  const { data } = useDay(day)
  const today = useToday()
  const now = useMinute()
  const schedule = useActedSchedule(data?.schedule)
  if (!data || !schedule) return null
  const lines = linesOf(schedule, deviceZone(), day, now)
  const beside = data.photos.length + data.notes.length + data.finished.length > 0
  const past = day < today
  const viewer = photo && (
    <Suspense>
      <PhotoViewer photos={data.photos} id={photo} onShow={({ id }) => onPhoto(id)} onClose={() => onPhoto()} />
    </Suspense>
  )
  const plan = (
    <div>
      {lines.length > 0 ? (
        <ul>
          {lines.map((line) => (
            <DayRow key={line.key} line={line} />
          ))}
        </ul>
      ) : (
        (!past || !beside) && (
          <p className="py-1 font-serif text-[20px] leading-7 text-muted-foreground">
            {past ? "Nothing was planned." : "Nothing planned."}
          </p>
        )
      )}
      {!past && <QuickAdd key={day} day={day} placeholder={`Add to ${said(day)}, like “Call Anna at 15:00”`} className="mt-3" />}
      {data.done.length > 0 && (
        <Section title="Also done" note={plural(data.done.length, "task")}>
          <ul>
            {data.done.map(
              (task) =>
                task.type === "task" && (
                  <DayRow key={task.id} line={{ key: task.id, item: task, time: "", until: "", state: "over", hint: "" }} />
                ),
            )}
          </ul>
        </Section>
      )}
    </div>
  )
  if (!beside)
    return (
      <div className="max-w-2xl">
        {plan}
        {viewer}
      </div>
    )
  return (
    <div className="@container">
      {viewer}
      <div className="grid gap-x-14 gap-y-8 @4xl:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)]">
        {plan}
        <div>
          {data.photos.length > 0 && (
            <Section title="Photos" note={data.photos.length > 1 ? data.photos.length : undefined}>
              <PhotoStrip photos={data.photos} onOpen={(p) => onPhoto(p.id)} />
            </Section>
          )}
          {data.finished.length > 0 && <Finished items={data.finished} />}
          {data.notes.length > 0 && (
            <Section title="Notes begun">
              <NoteLines cards={data.notes} />
            </Section>
          )}
        </div>
      </div>
    </div>
  )
}

function Finished({ items }: { items: Entity[] }) {
  return (
    <Section title="Finished">
      <ul className="flex flex-wrap gap-4">
        {items.map((item) => {
          if (!(item.type in KINDS)) return null
          if (item.type === "article")
            return (
              <li key={item.id} className="w-full">
                <Link to="/library/$id/read" params={{ id: item.id }} className="text-[15px] hover:underline">
                  {item.title || "Untitled"}
                </Link>
                <span className="ml-2 text-[13px] text-muted-foreground">Article</span>
              </li>
            )
          if (item.type !== "movie" && item.type !== "show" && item.type !== "book" && item.type !== "game" && item.type !== "podcast")
            return null
          return (
            <li key={item.id} className="w-24">
              <Link to="/library/$id" params={{ id: item.id }} className="group block">
                <Poster src={coverOf(item)} title={item.title} kind={item.type} />
                <span className="mt-1.5 line-clamp-2 text-[13px] leading-4 group-hover:underline">{item.title}</span>
              </Link>
            </li>
          )
        })}
      </ul>
    </Section>
  )
}
