import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { BarChart3 } from "lucide-react"
import { useState, type ReactNode } from "react"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import type { Song } from "@/api/schema"
import { FilterChips, Section } from "@/components/page"
import { Teach } from "@/components/teach"
import { plural } from "@/lib/utils"
import { playQueue } from "./player"
import { queueOf, useAllSongs } from "./songs"

const spans = [
  { id: "7", label: "7 days" },
  { id: "30", label: "30 days" },
  { id: "0", label: "All time" },
] as const

function howLong(seconds: number) {
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${minutes} min`
  const rest = minutes % 60
  return `${Math.floor(minutes / 60)}h${rest ? ` ${rest}m` : ""}`
}

export function MusicStats() {
  const [span, setSpan] = useState<(typeof spans)[number]["id"]>("30")
  const days = Number(span)
  const { data } = useQuery({
    queryKey: [...keys.listens, days],
    queryFn: () => unwrap(api.GET("/api/v1/music/stats", { params: { query: { days } } })),
  })
  const top = data?.top_tracks.slice(0, 10) ?? []
  const recent = data?.recent.slice(0, 8) ?? []
  const ids = [...new Set([...top, ...recent].map((t) => t.track_id))]
  const { data: there } = useAllSongs({ ids }, ids.length > 0)
  const songs = new Map(there?.songs.map((s) => [s.id, s]))
  const playFrom = (list: { track_id: string }[], id: string) => {
    const queue = [...new Set(list.map((t) => t.track_id))].flatMap((x) => songs.get(x) ?? [])
    const from = queue.findIndex((s) => s.id === id)
    void playQueue(queueOf(queue), { from, song: queue[from] })
  }

  return (
    <div className="space-y-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <div className="font-serif text-[40px] leading-none font-medium tracking-tight tabular-nums">
            {data ? plural(data.total_plays, "play") : "—"}
          </div>
          {data && data.total_plays > 0 && (
            <div className="mt-1 text-sm text-muted-foreground tabular-nums">
              {howLong(data.total_seconds)} across {plural(data.unique_tracks, "song")}
            </div>
          )}
        </div>
        <FilterChips value={span} onChange={setSpan} options={spans} />
      </div>
      {data?.total_plays === 0 && (
        <Teach icon={BarChart3} title="No plays recorded yet">
          Plays are logged automatically once you listen to a song for 30 seconds.
        </Teach>
      )}
      {data && data.total_plays > 0 && (
        <div className="grid grid-cols-1 gap-8 lg:grid-cols-2">
          <Section title="Top songs" className="mt-0">
            <div className="divide-y rounded-xl border">
              {top.map((t, i) => (
                <PlayedRow
                  key={t.track_id}
                  number={i + 1}
                  song={songs.get(t.track_id)}
                  title={t.title}
                  artist={t.artist}
                  onPlay={() => playFrom(top, t.track_id)}
                >
                  {plural(t.plays, "play")}
                </PlayedRow>
              ))}
            </div>
          </Section>
          <div className="space-y-8">
            {data.top_artists.length > 0 && (
              <Section title="Top artists" className="mt-0">
                <div className="divide-y rounded-xl border">
                  {data.top_artists.slice(0, 8).map((a, i) => (
                    <div key={a.artist_id || a.name} className="flex items-center gap-3 px-3 py-2 text-sm">
                      <span className="w-5 shrink-0 text-right text-xs text-muted-foreground tabular-nums">{i + 1}</span>
                      {a.artist_id ? (
                        <Link to="/music/$id" params={{ id: a.artist_id }} className="min-w-0 flex-1 truncate font-medium hover:underline">
                          {a.name}
                        </Link>
                      ) : (
                        <span className="min-w-0 flex-1 truncate font-medium">{a.name}</span>
                      )}
                      <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{plural(a.plays, "play")}</span>
                    </div>
                  ))}
                </div>
              </Section>
            )}
            {recent.length > 0 && (
              <Section title="Recently played" className="mt-0">
                <div className="divide-y rounded-xl border">
                  {recent.map((r) => (
                    <PlayedRow
                      key={`${r.track_id} ${r.played_at}`}
                      song={songs.get(r.track_id)}
                      title={r.title}
                      artist={r.artist}
                      onPlay={() => playFrom(recent, r.track_id)}
                    >
                      {new Date(r.played_at).toLocaleDateString(undefined, { month: "short", day: "numeric" })}
                    </PlayedRow>
                  ))}
                </div>
              </Section>
            )}
          </div>
        </div>
      )}
    </div>
  )
}

function PlayedRow({
  number,
  song,
  title,
  artist,
  onPlay,
  children,
}: {
  number?: number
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
      className="flex w-full items-center gap-3 px-3 py-2 text-left text-sm hover:bg-accent/60 disabled:opacity-60"
    >
      {number && <span className="w-5 shrink-0 text-right text-xs text-muted-foreground tabular-nums">{number}</span>}
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium">{title}</span>
        {artist && <span className="block truncate text-xs text-muted-foreground">{artist}</span>}
      </span>
      <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{children}</span>
    </button>
  )
}
