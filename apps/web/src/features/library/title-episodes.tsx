import { useQuery } from "@tanstack/react-query"
import { format, formatDistanceToNow, parseISO } from "date-fns"
import { Check, ChevronRight } from "lucide-react"
import { useMemo, useState } from "react"
import { toast } from "sonner"
import { api, unwrap, type Entity } from "@/api/client"
import { keys } from "@/api/hooks"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { cn, plural } from "@/lib/utils"
import { mediaMeta, today, useLogViewings, useRefreshPodcast, useRemoveViewing, useShowEpisodes, type EpisodeItem } from "./api"
import { Progress } from "./bits"

const md = mediaMeta

const isDone = (e: EpisodeItem) => (e.properties as Record<string, unknown>).done === true

const airedBy = (on: string) => (e: EpisodeItem) => {
  const a = md(e, "aired") as string | undefined
  return !!a && a <= on
}

export function Episodes({ show }: { show: Entity }) {
  const { data: episodes = [], isLoading } = useShowEpisodes(show.id)
  const isAired = airedBy(today())
  const seasons = useMemo(() => {
    const map = new Map<number, EpisodeItem[]>()
    for (const e of episodes) map.set(e.season, [...(map.get(e.season) ?? []), e])
    return [...map.entries()]
  }, [episodes])
  const regular = episodes.filter((e) => e.season > 0 && isAired(e))
  const watchedCount = regular.filter(isDone).length

  if (isLoading) return null
  return (
    <>
      <section className="mt-10">
        <div className="mb-3 flex items-baseline gap-3">
          <h2 className="text-sm font-semibold">Episodes</h2>
          <span className="text-xs text-muted-foreground tabular-nums">
            {watchedCount}/{regular.length} watched
          </span>
          <Progress done={watchedCount} total={regular.length} className="w-32 self-center" />
        </div>
        {episodes.length === 0 ? (
          <p className="text-sm text-muted-foreground">No episodes known yet.</p>
        ) : (
          <div className="space-y-2">
            {seasons.map(([season, eps]) => (
              <Season key={season} season={season} episodes={eps} isAired={isAired} />
            ))}
          </div>
        )}
      </section>
    </>
  )
}

const olderStep = 50

export function PodcastEpisodes({ podcast }: { podcast: Entity }) {
  const { data: episodes = [], isLoading } = useShowEpisodes(podcast.id)
  useRefreshPodcast(podcast.id)
  const [count, setCount] = useState(20)
  const newest = useMemo(() => [...episodes].reverse(), [episodes])
  const isAired = airedBy(today())
  const heard = episodes.filter(isDone).length

  if (isLoading) return null
  return (
    <section className="mt-10">
      <div className="mb-3 flex items-baseline gap-3">
        <h2 className="text-sm font-semibold">Episodes</h2>
        {episodes.length > 0 && (
          <span className="text-xs text-muted-foreground tabular-nums">
            {heard}/{episodes.length} listened
          </span>
        )}
      </div>
      {episodes.length === 0 ? (
        <p className="text-sm text-muted-foreground">No episodes known yet.</p>
      ) : (
        <>
          <ul className="divide-y rounded-xl border">
            {newest.slice(0, count).map((e) => (
              <EpisodeRow key={e.id} episode={e} aired={isAired(e)} podcast />
            ))}
          </ul>
          {newest.length > count && (
            <button onClick={() => setCount((c) => c + olderStep)} className="mt-2 text-xs text-muted-foreground hover:text-foreground">
              Show older
            </button>
          )}
        </>
      )}
    </section>
  )
}

function Season({ season, episodes, isAired }: { season: number; episodes: EpisodeItem[]; isAired: (e: EpisodeItem) => boolean }) {
  const aired = episodes.filter(isAired)
  const seen = aired.filter(isDone).length
  const complete = aired.length > 0 && seen === aired.length
  const [open, setOpen] = useState(season > 0 && !complete)
  const log = useLogViewings()
  const unwatched = aired.filter((e) => !isDone(e))

  return (
    <div className="rounded-xl border">
      <div className="flex items-center gap-3 px-3 py-2">
        <button onClick={() => setOpen((o) => !o)} className="flex flex-1 items-center gap-2 text-left text-sm font-medium">
          <ChevronRight className={cn("size-4 opacity-50 transition-transform", open && "rotate-90")} />
          {season === 0 ? "Specials" : `Season ${season}`}
          <span className="font-normal text-muted-foreground tabular-nums">
            {seen}/{aired.length}
          </span>
          {complete && <Check className="size-3.5 text-emerald-500" />}
        </button>
        {unwatched.length > 0 && (
          <button
            disabled={log.isPending}
            onClick={() =>
              log.mutate(
                { ids: unwatched.map((e) => e.id) },
                {
                  onSuccess: () => toast.success(`Marked ${plural(unwatched.length, "episode")} watched`),
                },
              )
            }
            className="rounded-md px-2 py-1 text-xs text-muted-foreground hover:bg-accent hover:text-foreground"
          >
            Mark season watched
          </button>
        )}
      </div>
      {open && (
        <ul className="divide-y border-t">
          {episodes.map((e) => (
            <EpisodeRow key={e.id} episode={e} aired={isAired(e)} />
          ))}
        </ul>
      )}
    </div>
  )
}

function EpisodeRow({ episode: e, aired, podcast }: { episode: EpisodeItem; aired: boolean; podcast?: boolean }) {
  const log = useLogViewings()
  const remove = useRemoveViewing()
  const [expanded, setExpanded] = useState(false)
  const { data: full } = useQuery({
    queryKey: keys.entity(e.id),
    queryFn: async () => (await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: e.id } } }))).entity,
    enabled: expanded,
  })
  const airedOn = md(e, "aired") as string | undefined
  const watched = isDone(e)
  const runtime = md(e, "runtime")
  const overview = expanded ? String(full?.body || md(e, "overview") || "").trim() : ""

  const logOn = () => log.mutate({ ids: [e.id] })

  return (
    <li className={cn("text-sm", !aired && "text-muted-foreground")}>
      <div className="flex items-center gap-3 px-3 py-1.5">
        {watched ? (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                title={podcast ? "Listened" : "Watched"}
                className="flex size-6 shrink-0 items-center justify-center rounded-full bg-foreground text-background"
              >
                <Check className="size-3.5" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start">
              <DropdownMenuItem onSelect={() => remove.mutate(e.id)}>
                {podcast ? "Mark not listened" : "Remove last viewing"}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        ) : (
          <button
            title={podcast ? "Mark listened" : aired ? "Mark watched today" : "Not aired yet"}
            disabled={log.isPending}
            onClick={logOn}
            className="flex size-6 shrink-0 items-center justify-center rounded-full border hover:border-foreground hover:bg-accent"
          >
            <Check className="size-3.5 opacity-0 hover:opacity-60" />
          </button>
        )}
        <button onClick={() => setExpanded((x) => !x)} className="flex min-w-0 flex-1 items-baseline gap-2 text-left">
          {!podcast && <span className="w-8 shrink-0 text-xs text-muted-foreground tabular-nums">{e.number}</span>}
          <span className="truncate">{e.title}</span>
        </button>
        <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
          {airedOn
            ? aired
              ? format(parseISO(airedOn), "MMM d, yyyy")
              : `Airs ${formatDistanceToNow(parseISO(airedOn), { addSuffix: true })}`
            : "TBA"}
          {podcast && typeof runtime === "number" && runtime > 0 && ` · ${runtime} min`}
        </span>
      </div>
      {expanded && overview && (
        <div className="space-y-3 bg-muted/30 px-3 py-3 pl-12">
          <p className="max-w-prose text-muted-foreground">{overview}</p>
        </div>
      )}
    </li>
  )
}
