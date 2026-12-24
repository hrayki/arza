import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { BarChart3, Play } from "lucide-react"
import { useState, type ReactNode } from "react"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import type { Song } from "@/api/schema"
import { FilterChips, listed, PageTools, Section } from "@/components/page"
import { Sideways } from "@/components/sideways"
import { Teach } from "@/components/teach"
import { moment } from "@/lib/dates"
import { cn, plural } from "@/lib/utils"
import { Cover } from "./covers"
import { inWords } from "./lengths"
import { playQueue } from "./player"
import { coverOf, queueOf, songCover, useAllSongs, useMusic } from "./songs"

const spans = [
  { id: "7", label: "7 days", says: "in the last 7 days" },
  { id: "30", label: "30 days", says: "in the last 30 days" },
  { id: "365", label: "A year", says: "in the last year" },
  { id: "0", label: "All time", says: "since the first one" },
] as const

export function MusicStats() {
  const [span, setSpan] = useState<(typeof spans)[number]["id"]>("30")
  const { data } = useQuery({
    queryKey: [...keys.listens, Number(span)],
    queryFn: async () => ({
      ...(await unwrap(api.GET("/api/v1/music/stats", { params: { query: { days: Number(span) } } }))),
      span,
    }),
    placeholderData: (was) => was,
  })
  const { data: library } = useMusic()
  const top = data?.top_tracks.slice(0, 10) ?? []
  const recent = data?.recent.slice(0, 10) ?? []
  const ids = [...new Set([...top, ...recent].map((t) => t.track_id))]
  const { data: there } = useAllSongs({ ids }, ids.length > 0)
  const songs = new Map(there?.songs.map((s) => [s.id, s]))
  const artists = new Map(library?.artists.map((a) => [a.id, a]))
  const playFrom = (list: { track_id: string }[], id: string) => {
    const queue = [...new Set(list.map((t) => t.track_id))].flatMap((x) => songs.get(x) ?? [])
    const from = queue.findIndex((s) => s.id === id)
    void playQueue(queueOf(queue), { from, song: queue[from] })
  }

  return (
    <>
      <PageTools>
        <FilterChips value={span} onChange={setSpan} options={spans} label="When" />
      </PageTools>
      {data?.total_plays === 0 && (
        <Teach icon={BarChart3} title={data.span === "0" ? "Nothing played yet" : "Nothing played in that time"}>
          A song counts once you've listened to it for 30 seconds, or to half of a shorter one.
        </Teach>
      )}
      {data && data.total_plays > 0 && (
        <>
          <p className="font-serif text-[40px] leading-[1.2] font-medium tracking-tight lining-nums max-md:text-[32px]">
            {inWords(data.total_seconds)}
          </p>
          <p className="mb-8 text-[15px] text-muted-foreground tabular-nums">
            {plural(data.total_plays, "play")} of {plural(data.unique_tracks, "song")}, {spans.find((s) => s.id === data.span)?.says}
          </p>
          {data.top_artists.length > 0 && (
            <Section title="Artists you played most" className="mt-0">
              <Sideways className="gap-5 max-md:gap-4">
                {data.top_artists.slice(0, 10).map((a) => {
                  const known = a.artist_id ? artists.get(a.artist_id) : undefined
                  const face = (
                    <>
                      <Cover src={known && coverOf(known)} name={a.name} round />
                      <span className="mt-2 block truncate text-[14px] leading-5 font-medium group-hover:underline">{a.name}</span>
                      <span className="block text-[13px] text-muted-foreground tabular-nums">{plural(a.plays, "play")}</span>
                    </>
                  )
                  const style = "group block w-28 shrink-0 text-center max-md:w-24"
                  return a.artist_id ? (
                    <Link key={a.artist_id} to="/music/$id" params={{ id: a.artist_id }} className={style}>
                      {face}
                    </Link>
                  ) : (
                    <div key={a.name} className={style}>
                      {face}
                    </div>
                  )
                })}
              </Sideways>
            </Section>
          )}
          <div className="mt-10 grid gap-x-14 gap-y-8 lg:grid-cols-2">
            <Section title="Songs you played most" className="mt-0">
              {top.map((t) => (
                <Played
                  key={t.track_id}
                  song={songs.get(t.track_id)}
                  title={t.title}
                  artist={t.artist}
                  onPlay={() => playFrom(top, t.track_id)}
                >
                  {plural(t.plays, "play")}
                </Played>
              ))}
            </Section>
            {recent.length > 0 && (
              <Section title="Lately" className="mt-0">
                {recent.map((r) => (
                  <Played
                    key={`${r.track_id} ${r.played_at}`}
                    song={songs.get(r.track_id)}
                    title={r.title}
                    artist={r.artist}
                    onPlay={() => playFrom(recent, r.track_id)}
                  >
                    {moment(r.played_at)}
                  </Played>
                ))}
              </Section>
            )}
          </div>
        </>
      )}
    </>
  )
}

function Played({
  song,
  title,
  artist,
  onPlay,
  children,
}: {
  song?: Song
  title: string
  artist?: string
  onPlay: () => void
  children: ReactNode
}) {
  return (
    <button
      disabled={!song}
      onClick={onPlay}
      aria-label={`Play ${title}`}
      className={cn(listed, "group min-h-13 w-[calc(100%+1rem)] text-left disabled:opacity-60 max-md:min-h-14")}
    >
      <span className="relative size-10 shrink-0">
        <Cover src={song && songCover(song)} name={song?.album || title} className="rounded-md" />
        <span className="absolute inset-0 hidden items-center justify-center rounded-md bg-black/45 text-white group-enabled:group-hover:flex">
          <Play className="size-4 fill-current" />
        </span>
      </span>
      <span className="min-w-0 flex-1">
        <span className="block truncate text-[15px] leading-5">{title}</span>
        {artist && <span className="block truncate text-[13px] leading-5 text-muted-foreground">{artist}</span>}
      </span>
      <span className="shrink-0 text-[13px] text-muted-foreground tabular-nums">{children}</span>
    </button>
  )
}
