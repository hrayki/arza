import { Link } from "@tanstack/react-router"
import { Check } from "lucide-react"
import { toast } from "sonner"
import { mediaMeta, statusLabel, useLogViewings, useUpNext, type MediaKind, type UpNextEntry, type UpNextSeries } from "./api"
import { Poster, Progress } from "./bits"
import { kindInfo } from "./kinds"

type Episode = UpNextEntry & { next_episode: NonNullable<UpNextEntry["next_episode"]> }
type Title = UpNextEntry & { series: UpNextSeries }

const numberOf = (s: UpNextSeries) => (s.label ? (/^\d+$/.test(s.label) ? `#${s.label}` : s.label) : `#${s.position}`)

export function UpNext({ kind }: { kind?: MediaKind }) {
  const { data = [] } = useUpNext()
  const shown = (kind ? data.filter((u) => u.item.type === kind) : data).filter((u) => u.next_episode || u.series)
  if (!shown.length) return null
  return (
    <section className="mt-6">
      <h2 className="mb-2 text-sm font-semibold">Up next</h2>
      <div className="flex gap-3 overflow-x-auto pb-2">
        {shown.map((u) => (u.next_episode ? <EpisodeRow key={u.item.id} u={u as Episode} /> : <TitleRow key={u.item.id} u={u as Title} />))}
      </div>
    </section>
  )
}

function Done({ label, onClick, disabled }: { label: string; onClick: () => void; disabled: boolean }) {
  return (
    <button
      title={label}
      aria-label={label}
      disabled={disabled}
      onClick={onClick}
      className="flex size-8 shrink-0 items-center justify-center self-center rounded-full border hover:bg-accent"
    >
      <Check className="size-4" />
    </button>
  )
}

function EpisodeRow({ u }: { u: Episode }) {
  const log = useLogViewings()
  const ep = u.next_episode
  const season = Number((ep.properties as Record<string, unknown>)?.season ?? 0)
  const num = Number((ep.properties as Record<string, unknown>)?.number ?? 0)
  const epLabel = u.item.type === "show" && season > 0 ? `S${season}E${num} · ${ep.title}` : ep.title
  return (
    <div className="flex w-72 shrink-0 gap-3 rounded-xl border p-2.5">
      <Link to="/library/$id" params={{ id: u.item.id }} className="w-14 shrink-0">
        <Poster src={mediaMeta(u.item, "thumb")} title={u.item.title} kind={u.item.type} />
      </Link>
      <div className="flex min-w-0 flex-1 flex-col">
        <Link to="/library/$id" params={{ id: u.item.id }} className="truncate text-sm font-medium hover:underline">
          {u.item.title}
        </Link>
        <div className="truncate text-xs text-muted-foreground">{epLabel}</div>
        <Progress done={u.watched} total={u.total} className="mt-auto" />
      </div>
      <Done
        label={u.item.type === "podcast" ? `Mark ${ep.title} listened` : `Mark ${ep.title} watched today`}
        disabled={log.isPending}
        onClick={() =>
          log.mutate(
            { ids: [ep.id] },
            { onSuccess: () => toast.success(u.item.type === "podcast" ? `Listened: ${ep.title}` : `Watched S${season}E${num}`) },
          )
        }
      />
    </div>
  )
}

function TitleRow({ u }: { u: Title }) {
  const log = useLogViewings()
  const it = u.item
  const episodic = it.type === "show" || it.type === "podcast"
  const done = statusLabel("done", it.type)
  return (
    <div className="flex w-72 shrink-0 gap-3 rounded-xl border p-2.5">
      <Link to="/library/$id" params={{ id: it.id }} className="w-14 shrink-0">
        <Poster src={mediaMeta(it, "thumb")} title={it.title} kind={it.type} />
      </Link>
      <div className="flex min-w-0 flex-1 flex-col">
        <Link to="/library/series/$id" params={{ id: u.series.id }} className="truncate text-sm font-medium hover:underline">
          {u.series.title}
        </Link>
        <Link to="/library/$id" params={{ id: it.id }} className="flex gap-1.5 text-xs text-muted-foreground hover:text-foreground">
          <span className="shrink-0 tabular-nums">{numberOf(u.series)}</span>
          <span className="truncate">{it.title}</span>
        </Link>
        <Progress done={u.series.done} total={u.series.total} className="mt-auto" />
      </div>
      {!episodic && (
        <Done
          label={`Mark ${it.title} ${done.toLowerCase()}`}
          disabled={log.isPending}
          onClick={() => log.mutate({ ids: [it.id] }, { onSuccess: () => toast.success(`${kindInfo(it.type).doneVerb}: ${it.title}`) })}
        />
      )}
    </div>
  )
}
