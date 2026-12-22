import { Link } from "@tanstack/react-router"
import { Check } from "lucide-react"
import { toast } from "sonner"
import { useUpdateEntity } from "@/api/hooks"
import type { EpisodeEntity, UpNextItem, UpNextSeries } from "@/api/schema"
import { coverOf, statusLabel, useMarkEpisodes, useUpNext, type MediaKind } from "./api"
import { Poster, Progress } from "./bits"
import { kindInfo } from "./kinds"

const numberOf = (s: UpNextSeries) => (s.label ? (/^\d+$/.test(s.label) ? `#${s.label}` : s.label) : `#${s.position}`)

export function UpNext({ kind }: { kind?: MediaKind }) {
  const { data = [] } = useUpNext()
  const shown = data.filter((u) => (!kind || u.item.type === kind) && (u.next_episode || u.series))
  if (!shown.length) return null
  return (
    <section className="mt-6">
      <h2 className="mb-2 text-sm font-semibold">Up next</h2>
      <div className="flex gap-3 overflow-x-auto pb-2">
        {shown.map((u) =>
          u.next_episode ? (
            <EpisodeRow key={u.item.id} u={u} episode={u.next_episode} />
          ) : (
            u.series && <TitleRow key={u.item.id} item={u.item} series={u.series} />
          ),
        )}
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

function EpisodeRow({ u, episode: ep }: { u: UpNextItem; episode: EpisodeEntity }) {
  const mark = useMarkEpisodes()
  const { season = 0, number: num = 0 } = ep.properties
  const epLabel = u.item.type === "show" && season > 0 ? `S${season}E${num} · ${ep.title}` : ep.title
  return (
    <div className="flex w-72 shrink-0 gap-3 rounded-xl border p-2.5">
      <Link to="/library/$id" params={{ id: u.item.id }} className="w-14 shrink-0">
        <Poster src={coverOf(u.item)} title={u.item.title} kind={u.item.type} />
      </Link>
      <div className="flex min-w-0 flex-1 flex-col">
        <Link to="/library/$id" params={{ id: u.item.id }} className="truncate text-sm font-medium hover:underline">
          {u.item.title}
        </Link>
        <div className="truncate text-xs text-muted-foreground">{epLabel}</div>
        <Progress done={u.watched} total={u.total} className="mt-auto" />
      </div>
      <Done
        label={u.item.type === "podcast" ? `Mark ${ep.title} listened` : `Mark ${ep.title} watched`}
        disabled={mark.isPending}
        onClick={() =>
          mark.mutate(
            { ids: [ep.id], done: true },
            { onSuccess: () => toast.success(u.item.type === "podcast" ? `Listened: ${ep.title}` : `Watched S${season}E${num}`) },
          )
        }
      />
    </div>
  )
}

function TitleRow({ item: it, series }: { item: UpNextItem["item"]; series: UpNextSeries }) {
  const update = useUpdateEntity()
  const episodic = it.type === "show" || it.type === "podcast"
  const done = statusLabel("done", it.type)
  return (
    <div className="flex w-72 shrink-0 gap-3 rounded-xl border p-2.5">
      <Link to="/library/$id" params={{ id: it.id }} className="w-14 shrink-0">
        <Poster src={coverOf(it)} title={it.title} kind={it.type} />
      </Link>
      <div className="flex min-w-0 flex-1 flex-col">
        <Link to="/library/series/$id" params={{ id: series.id }} className="truncate text-sm font-medium hover:underline">
          {series.title}
        </Link>
        <Link to="/library/$id" params={{ id: it.id }} className="flex gap-1.5 text-xs text-muted-foreground hover:text-foreground">
          <span className="shrink-0 tabular-nums">{numberOf(series)}</span>
          <span className="truncate">{it.title}</span>
        </Link>
        <Progress done={series.done} total={series.total} className="mt-auto" />
      </div>
      {!episodic && (
        <Done
          label={`Mark ${it.title} ${done.toLowerCase()}`}
          disabled={update.isPending}
          onClick={() =>
            update.mutate(
              { id: it.id, properties: { status: "done" } },
              { onSuccess: () => toast.success(`${kindInfo(it.type).doneVerb}: ${it.title}`) },
            )
          }
        />
      )}
    </div>
  )
}
