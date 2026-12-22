import { useQuery } from "@tanstack/react-query"
import { Check, ChevronRight } from "lucide-react"
import { useMemo, useState } from "react"
import { toast } from "sonner"
import { entityQuery } from "@/api/hooks"
import { listed, Section } from "@/components/page"
import { Rows } from "@/components/virtual"
import { fullDay, shortDay } from "@/lib/dates"
import { cn, counted, plural } from "@/lib/utils"
import { isOut, useMarkEpisodes, useRefreshPodcast, useShowEpisodes, type EpisodeItem } from "./api"

const isDone = (e: EpisodeItem) => e.properties.done === true

const countsFor = (episodes: EpisodeItem[]) => episodes.filter((e) => e.season > 0 && isOut(e))

export function nextOf(episodes: EpisodeItem[], podcast: boolean): EpisodeItem | undefined {
  if (podcast) return episodes.findLast((e) => isOut(e) && !isDone(e))
  const out = countsFor(episodes)
  const last = out.findLastIndex(isDone)
  return out.slice(last + 1).find((e) => !isDone(e)) ?? out.find((e) => !isDone(e))
}

export const soonest = (episodes: EpisodeItem[]) =>
  episodes.filter((e) => e.metadata.aired && !isOut(e)).sort((a, b) => (a.metadata.aired ?? "").localeCompare(b.metadata.aired ?? ""))[0]

export const seenOf = (episodes: EpisodeItem[], podcast: boolean) => {
  const all = podcast ? episodes : countsFor(episodes)
  return { done: all.filter(isDone).length, total: all.length }
}

export function Episodes({ of, podcast }: { of: string; podcast: boolean }) {
  const { data } = useShowEpisodes(of)
  return (
    <>
      {podcast && <Fresh id={of} />}
      {data && <EpisodeList episodes={data} podcast={podcast} />}
    </>
  )
}

function Fresh({ id }: { id: string }) {
  useRefreshPodcast(id)
  return null
}

function EpisodeList({ episodes, podcast }: { episodes: EpisodeItem[]; podcast: boolean }) {
  const { done, total } = seenOf(episodes, podcast)
  const seasons = useMemo(() => {
    const map = new Map<number, EpisodeItem[]>()
    for (const e of episodes) map.set(e.season, [...(map.get(e.season) ?? []), e])
    return [...map.entries()].sort(([a], [b]) => (a || Infinity) - (b || Infinity))
  }, [episodes])
  const newest = useMemo(() => [...episodes].reverse(), [episodes])
  const current = nextOf(episodes, podcast)?.season ?? seasons.at(-1)?.[0]
  return (
    <Section title="Episodes" note={total > 0 ? `${counted(done)} of ${counted(total)} ${podcast ? "listened" : "watched"}` : undefined}>
      {episodes.length === 0 ? (
        <p className="text-[15px] text-muted-foreground">No episodes known yet.</p>
      ) : podcast ? (
        <Rows count={newest.length} height={36} keyOf={(i) => newest[i].id}>
          {(i) => <EpisodeRow episode={newest[i]} podcast />}
        </Rows>
      ) : (
        <div className="divide-y border-y">
          {seasons.map(([season, eps]) => (
            <Season key={season} season={season} episodes={eps} begins={season === current || seasons.length === 1} />
          ))}
        </div>
      )}
    </Section>
  )
}

function Season({ season, episodes, begins }: { season: number; episodes: EpisodeItem[]; begins: boolean }) {
  const aired = episodes.filter(isOut)
  const seen = aired.filter(isDone).length
  const complete = aired.length > 0 && seen === aired.length
  const [open, setOpen] = useState(begins)
  const mark = useMarkEpisodes()
  const left = aired.filter((e) => !isDone(e))
  return (
    <div>
      <div className="flex min-h-11 items-center gap-3">
        <button
          onClick={() => setOpen((o) => !o)}
          aria-expanded={open}
          className="flex h-11 flex-1 items-center gap-2 text-left text-[15px]"
        >
          <ChevronRight className={cn("size-4 text-muted-foreground transition-transform", open && "rotate-90")} />
          {season === 0 ? "Specials" : `Season ${season}`}
          <span className="text-[13px] text-muted-foreground tabular-nums">
            {aired.length === 0 ? "Not out yet" : complete ? "All watched" : `${seen} of ${aired.length}`}
          </span>
        </button>
        {open && left.length > 0 && (
          <button
            disabled={mark.isPending}
            onClick={() =>
              mark.mutate(
                { ids: left.map((e) => e.id), done: true },
                {
                  onSuccess: () =>
                    void toast.success(`Marked ${plural(left.length, "episode")} watched`, {
                      action: { label: "Undo", onClick: () => mark.mutate({ ids: left.map((e) => e.id), done: false }) },
                    }),
                },
              )
            }
            className="h-8 rounded-md px-2 text-[13px] text-muted-foreground hover:bg-accent hover:text-foreground max-md:h-11"
          >
            Mark all watched
          </button>
        )}
      </div>
      {open && (
        <ul className="pb-3 md:pl-6">
          {episodes.map((e) => (
            <EpisodeRow key={e.id} episode={e} />
          ))}
        </ul>
      )}
    </div>
  )
}

function EpisodeRow({ episode: e, podcast }: { episode: EpisodeItem; podcast?: boolean }) {
  const mark = useMarkEpisodes()
  const [expanded, setExpanded] = useState(false)
  const { data: full } = useQuery({ ...entityQuery(e.id), enabled: expanded })
  const { aired: day, runtime } = e.metadata
  const done = isDone(e)
  const out = isOut(e) || podcast
  const verb = podcast ? "listened" : "watched"
  const says = `Mark ${e.title} ${done ? `not ${verb}` : verb}`
  return (
    <div className={cn(!out && "text-muted-foreground")}>
      <div className={listed}>
        <button
          title={says}
          aria-label={says}
          aria-pressed={done}
          disabled={mark.isPending}
          onClick={() => mark.mutate({ ids: [e.id], done: !done })}
          className={cn(
            "group/check relative flex size-5 shrink-0 items-center justify-center rounded-full border-[1.5px] before:absolute before:-inset-2 max-md:before:-inset-[15px]",
            done ? "border-transparent bg-foreground/40 text-background" : "border-foreground/40 hover:bg-accent",
          )}
        >
          <Check className={cn("size-3", !done && "opacity-0 group-hover/check:opacity-50")} strokeWidth={3} />
        </button>
        <button
          onClick={() => setExpanded((x) => !x)}
          aria-expanded={expanded}
          className="flex min-w-0 flex-1 items-center gap-2 self-stretch text-left text-[15px]"
        >
          {!podcast && <span className="w-6 shrink-0 text-[13px] text-muted-foreground tabular-nums">{e.number}</span>}
          <span className={cn("truncate", done && "text-muted-foreground")}>{e.title}</span>
        </button>
        <span className="shrink-0 text-[13px] text-muted-foreground tabular-nums">
          {podcast && runtime ? <span className="mr-3 max-sm:hidden">{runtime} min</span> : null}
          {day ? (out ? shortDay(day) : `Out ${shortDay(day)}`) : "No date yet"}
        </span>
      </div>
      {expanded && (
        <p className="max-w-prose pt-1 pb-4 pl-8 text-[13px] leading-5 text-muted-foreground md:pl-16">
          {full ? full.body?.trim() || "Nothing is written about this one." : "…"}
          {day && out && <span className="mt-1 block">Out since {fullDay(day)}.</span>}
        </p>
      )}
    </div>
  )
}
