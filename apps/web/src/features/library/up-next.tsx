import { Link } from "@tanstack/react-router"
import { Check } from "lucide-react"
import { useMemo } from "react"
import { toast } from "sonner"
import { mediaMeta, statusLabel, useLogViewings, useUpNext, type LibraryItem, type MediaKind } from "./api"
import { Poster, Progress } from "./bits"
import { kindInfo } from "./kinds"
import type { SeriesView } from "./series-api"
import { currentOf, membersOf, statusOf, underway, type Member } from "./shelf"

type Episode = NonNullable<ReturnType<typeof useUpNext>["data"]>[number]

type Row =
  | { type: "episode"; at: string; entry: Episode }
  | { type: "title"; at: string; series: SeriesView; member: Member; done: number; total: number }

function inOrder(episodes: Episode[], series: SeriesView[], items: LibraryItem[]): Row[] {
  const byId = new Map(items.map((it) => [it.id, it]))
  const watching = new Set(episodes.map((u) => u.item.id))
  const active = (it: LibraryItem) => underway(it) || watching.has(it.id)
  const current = new Set<string>()
  const behind = new Set<string>()
  const rows: Row[] = []
  for (const view of series) {
    const members = membersOf(view, byId)
    if (members.length < 2 || !members.some((m) => active(m.item) || statusOf(m.item) === "done")) continue
    const cur = currentOf(members, active)
    for (const m of members) (m === cur ? current : behind).add(m.item.id)
    if (!cur || watching.has(cur.item.id)) continue
    rows.push({
      type: "title",
      at: members.reduce((a, m) => (m.item.updated_at > a ? m.item.updated_at : a), ""),
      series: view,
      member: cur,
      done: members.filter((m) => statusOf(m.item) === "done").length,
      total: members.length,
    })
  }
  for (const entry of episodes) {
    if (behind.has(entry.item.id) && !current.has(entry.item.id)) continue
    rows.push({ type: "episode", at: entry.item.updated_at, entry })
  }
  return rows.sort((a, b) => b.at.localeCompare(a.at))
}

export function UpNext({ kind, items, series }: { kind?: MediaKind; items: LibraryItem[]; series: SeriesView[] }) {
  const { data = [] } = useUpNext()
  const rows = useMemo(() => inOrder(data, series, items), [data, series, items])
  const shown = kind ? rows.filter((r) => (r.type === "episode" ? r.entry.item.type : r.member.item.type) === kind) : rows
  if (!shown.length) return null
  return (
    <section className="mt-6">
      <h2 className="mb-2 text-sm font-semibold">Up next</h2>
      <div className="flex gap-3 overflow-x-auto pb-2">
        {shown.map((r) =>
          r.type === "episode" ? <EpisodeRow key={r.entry.item.id} u={r.entry} /> : <TitleRow key={r.series.series.id} r={r} />,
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

function TitleRow({ r }: { r: Extract<Row, { type: "title" }> }) {
  const log = useLogViewings()
  const it = r.member.item
  const episodic = it.type === "show" || it.type === "podcast"
  const done = statusLabel("done", it.type)
  return (
    <div className="flex w-72 shrink-0 gap-3 rounded-xl border p-2.5">
      <Link to="/library/$id" params={{ id: it.id }} className="w-14 shrink-0">
        <Poster src={mediaMeta(it, "thumb")} title={it.title} kind={it.type} />
      </Link>
      <div className="flex min-w-0 flex-1 flex-col">
        <Link to="/library/series/$id" params={{ id: r.series.series.id }} className="truncate text-sm font-medium hover:underline">
          {r.series.series.title}
        </Link>
        <Link to="/library/$id" params={{ id: it.id }} className="flex gap-1.5 text-xs text-muted-foreground hover:text-foreground">
          <span className="shrink-0 tabular-nums">{r.member.number}</span>
          <span className="truncate">{it.title}</span>
        </Link>
        <Progress done={r.done} total={r.total} className="mt-auto" />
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
