import { Link } from "@tanstack/react-router"
import { format, parseISO } from "date-fns"
import { ArrowLeft, ArrowRight, Layers, Plus } from "lucide-react"
import { useState } from "react"
import { toast } from "sonner"
import type { TitleEntity } from "@/api/schema"
import { Fact } from "@/components/detail"
import { inlineField } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { cn } from "@/lib/utils"
import { Poster, Progress } from "./bits"
import { coverOf, useLibrary } from "./api"
import { useEntitySeries, useSeriesList, useSetSeriesItems } from "./series-api"
import { CreateSeriesDialog } from "./series-page"

const marc: Record<string, string> = {
  fre: "fr",
  ger: "de",
  dut: "nl",
  chi: "zh",
  gre: "el",
  cze: "cs",
  per: "fa",
  rum: "ro",
  wel: "cy",
  arm: "hy",
  baq: "eu",
  geo: "ka",
  ice: "is",
  mac: "mk",
  may: "ms",
  bur: "my",
  slo: "sk",
  tib: "bo",
  alb: "sq",
}

function languageName(code?: string) {
  if (!code) return ""
  try {
    return new Intl.DisplayNames(["en"], { type: "language" }).of(marc[code] ?? code) ?? code
  } catch {
    return code
  }
}

const factField = cn(inlineField, "-mx-2 h-6 w-[calc(100%+1rem)] font-medium placeholder:font-normal max-md:text-sm")

export function PageProgress({
  page: current,
  pages: total = 0,
  onChange,
}: {
  page: number
  pages?: number
  onChange: (page: number) => void
}) {
  const [typed, setTyped] = useState<string | null>(null)
  const draft = typed ?? String(current || "")
  const commit = () => {
    if (typed === null) return
    const n = Math.max(0, Math.round(Number(typed) || 0))
    if (n !== current) onChange(n)
    setTyped(null)
  }
  const pct = total > 0 ? Math.min(100, Math.round((current / total) * 100)) : null
  return (
    <div className="rounded-2xl border bg-card p-5 max-md:p-4">
      <div className="flex items-baseline gap-2">
        <label htmlFor="page" className="text-sm text-muted-foreground">
          Page
        </label>
        <input
          id="page"
          type="number"
          inputMode="numeric"
          min={0}
          max={total || undefined}
          value={draft}
          placeholder="0"
          onChange={(e) => setTyped(e.target.value)}
          onBlur={commit}
          onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
          style={{ width: `calc(${Math.max(draft.length, 1)}ch + 0.5rem)` }}
          className="-mx-1 [appearance:textfield] rounded-md bg-transparent px-1 text-[32px] leading-[1.2] font-semibold tabular-nums outline-none placeholder:text-muted-foreground/40 hover:bg-accent/60 focus:bg-accent/60 [&::-webkit-inner-spin-button]:appearance-none"
        />
        {total > 0 && <span className="text-sm text-muted-foreground tabular-nums">of {total}</span>}
        {pct !== null && <span className="ml-auto text-sm font-medium tabular-nums">{pct}%</span>}
      </div>
      {total > 0 && <Progress done={current} total={total} className="mt-3 h-1.5" />}
    </div>
  )
}

export function PageCell({ pages, onChange }: { pages?: number; onChange: (page: number) => void }) {
  const [draft, setDraft] = useState("")
  return (
    <Fact label={pages ? `Page, of ${pages}` : "Page"}>
      <input
        type="number"
        inputMode="numeric"
        min={0}
        value={draft}
        placeholder="Not started"
        onChange={(e) => setDraft(e.target.value)}
        onBlur={() => Number(draft) > 0 && onChange(Math.round(Number(draft)))}
        onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
        className={cn(factField, "[appearance:textfield] tabular-nums [&::-webkit-inner-spin-button]:appearance-none")}
      />
    </Fact>
  )
}

export function plainText(text: string) {
  return text
    .replace(/^\s*\[[^\]]+\]:\s*\S+.*$/gm, "")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/\(?\[([^\]]+)\]\[[^\]]*\]\)?/g, "$1")
    .replace(/(\*\*|__)(.+?)\1/g, "$2")
    .replace(/(^|[\s(])[*_]([^*_\n]+)[*_](?=[\s).,;:!?]|$)/gm, "$1$2")
    .replace(/^-{3,}\s*$/gm, "")
    .replace(/\n{3,}/g, "\n\n")
    .trim()
}

const minutes = (n?: number) => n && `${n} min`

function detailsOf(e: TitleEntity): (string | number | undefined)[] {
  switch (e.type) {
    case "movie":
      return [e.metadata.year, minutes(e.metadata.runtime)]
    case "show":
      return [e.metadata.year, minutes(e.metadata.runtime), e.metadata.network, e.metadata.air_status]
    case "book":
      return [e.metadata.authors?.join(", "), e.metadata.year, e.metadata.pages && `${e.metadata.pages} pages`]
    case "game":
      return [e.metadata.developers?.join(", "), e.metadata.year]
    case "podcast": {
      const { authors, year, episode_count, language, latest_episode } = e.metadata
      return [
        authors?.join(", "),
        year,
        episode_count && `${episode_count} episodes`,
        languageName(language?.slice(0, 2)),
        latest_episode && `latest ${format(parseISO(latest_episode), "MMM d, yyyy")}`,
      ]
    }
    case "article": {
      const { authors, year, site, reading_minutes } = e.metadata
      return [authors?.join(", "), year, site, reading_minutes && `${reading_minutes} min read`]
    }
  }
}

export const factsOf = (e: TitleEntity) => detailsOf(e).filter(Boolean)

function linksOf(e: TitleEntity): [string, string | undefined][] {
  switch (e.type) {
    case "article":
      return [["Open article", e.metadata.url]]
    case "movie":
      return [["On Wikipedia", e.metadata.wikipedia]]
    case "game": {
      const { wikipedia, steam_app_id } = e.metadata
      return [
        ["On Wikipedia", wikipedia],
        ["On Steam", steam_app_id && `https://store.steampowered.com/app/${steam_app_id}`],
      ]
    }
    case "podcast":
      return [["Website", e.metadata.website]]
    default:
      return []
  }
}

export function ExternalLinks({ entity }: { entity: TitleEntity }) {
  const links = linksOf(entity).filter(([, href]) => isWebAddress(href))
  if (!links.length) return null
  return (
    <div className="flex flex-wrap gap-2">
      {links.map(([label, href]) => (
        <a
          key={href}
          href={href}
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 rounded-md border px-2 py-1 text-xs hover:bg-accent"
        >
          {label} ↗
        </a>
      ))}
    </div>
  )
}

const isWebAddress = (href?: string) => /^https?:$/.test(URL.parse(href ?? "")?.protocol ?? "")

const releasedOn = ({ metadata }: TitleEntity) => metadata.released || String(metadata.year ?? "")

export function SeriesLine({ entity }: { entity: Exclude<TitleEntity, { type: "article" }> }) {
  const kind = entity.type
  const { series: catalogSeries = "", series_id: catalogSeriesId } = entity.metadata
  const { data: memberships = [] } = useEntitySeries(entity.id)
  const { data: sameKindSeries = [] } = useSeriesList(kind)
  const { data: items = [] } = useLibrary(kind)
  const setSeriesItems = useSetSeriesItems()
  const [picking, setPicking] = useState(false)
  const [creating, setCreating] = useState(false)

  const memberSeriesIds = new Set(memberships.map((m) => m.series.id))
  const joinable = sameKindSeries.filter((s) => !memberSeriesIds.has(s.series.id))
  const catalogSiblings =
    memberships.length === 0 && catalogSeries && catalogSeriesId
      ? items
          .filter((it) => it.id !== entity.id && it.metadata.series_id === catalogSeriesId)
          .sort((a, b) => releasedOn(a).localeCompare(releasedOn(b)))
      : []

  const attachToSeries = (ser: (typeof joinable)[number]) => {
    const members = ser.items.map((x, idx) => ({ id: x.item.id, position: x.position || idx + 1, label: x.label }))
    const next = [...members, { id: entity.id, position: Math.max(0, ...members.map((m) => m.position)) + 1 }]
    setSeriesItems.mutate(
      { id: ser.series.id, items: next },
      {
        onSuccess: () => {
          setPicking(false)
          toast.success(`Added to “${ser.series.title}”`)
        },
      },
    )
  }

  return (
    <section className="mt-10 space-y-5">
      {memberships.map((m) => (
        <div key={m.series.id} className="space-y-3 rounded-xl border p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <Link
              to="/library/series/$id"
              params={{ id: m.series.id }}
              className="inline-flex items-center gap-2 text-sm font-semibold hover:underline"
            >
              <Layers className="size-4 text-muted-foreground" />
              <span>Part of {m.series.title}</span>
              <span className="text-xs font-normal text-muted-foreground tabular-nums">
                {m.done}/{m.total}
              </span>
            </Link>
            <div className="flex items-center gap-1.5">
              {m.prev && (
                <Link
                  to="/library/$id"
                  params={{ id: m.prev.item.id }}
                  className="inline-flex items-center gap-1 rounded-md border px-2 py-1 text-xs hover:bg-accent"
                >
                  <ArrowLeft className="size-3" />
                  <span className="max-w-28 truncate">{m.prev.label || m.prev.item.title}</span>
                </Link>
              )}
              {m.next && (
                <Link
                  to="/library/$id"
                  params={{ id: m.next.item.id }}
                  className="inline-flex items-center gap-1 rounded-md border px-2 py-1 text-xs hover:bg-accent"
                >
                  <span className="max-w-28 truncate">{m.next.label || m.next.item.title}</span>
                  <ArrowRight className="size-3" />
                </Link>
              )}
            </div>
          </div>
          <ul className="space-y-1.5">
            {m.items.map((entry, idx) => {
              const current = entry.item.id === entity.id
              return (
                <li key={entry.item.id} className={cn("flex items-center gap-2 text-sm", current && "font-semibold")}>
                  <span className="w-12 shrink-0 truncate text-xs text-muted-foreground tabular-nums">{entry.label || `#${idx + 1}`}</span>
                  <Link
                    to="/library/$id"
                    params={{ id: entry.item.id }}
                    className={cn("flex min-w-0 items-center gap-1.5 hover:underline", current && "text-foreground")}
                  >
                    <Poster src={coverOf(entry.item)} title={entry.item.title} kind={entry.item.type} className="w-4 shrink-0" />
                    <span className="truncate">{entry.item.title}</span>
                  </Link>
                </li>
              )
            })}
          </ul>
        </div>
      ))}

      {catalogSiblings.length > 0 && (
        <div className="space-y-2">
          <div className="flex items-center justify-between gap-2">
            <h2 className="text-sm font-semibold">Part of {catalogSeries}</h2>
            <Button size="sm" variant="outline" onClick={() => setCreating(true)}>
              <Layers className="size-3.5" /> Create series
            </Button>
          </div>
          <ul className="space-y-1.5">
            {catalogSiblings.map((it) => (
              <li key={it.id} className="flex items-center gap-2 text-sm">
                <Link to="/library/$id" params={{ id: it.id }} className="flex min-w-0 items-center gap-1.5 font-medium hover:underline">
                  <Poster src={coverOf(it)} title={it.title} kind={it.type} className="w-4 shrink-0" />
                  <span className="truncate">{it.title}</span>
                </Link>
                {it.metadata.year && <span className="shrink-0 text-xs text-muted-foreground">{it.metadata.year}</span>}
              </li>
            ))}
          </ul>
        </div>
      )}

      <div>
        <Button size="sm" variant="outline" onClick={() => setPicking(true)}>
          <Plus className="size-3.5" /> {memberships.length ? "Add to another series" : "Add to series"}
        </Button>
      </div>

      <Dialog open={picking} onOpenChange={setPicking}>
        <DialogContent className="max-w-sm">
          <DialogHeader>
            <DialogTitle>Add to series</DialogTitle>
          </DialogHeader>
          <div className="space-y-3 pt-1">
            {joinable.length > 0 && (
              <div className="divide-y rounded-xl border">
                {joinable.map((s) => (
                  <button
                    key={s.series.id}
                    type="button"
                    disabled={setSeriesItems.isPending}
                    onClick={() => attachToSeries(s)}
                    className="flex w-full items-center justify-between px-3 py-2.5 text-left text-sm hover:bg-accent"
                  >
                    <span className="truncate font-medium">{s.series.title}</span>
                    <span className="shrink-0 text-xs text-muted-foreground tabular-nums">{s.total}</span>
                  </button>
                ))}
              </div>
            )}
            <Button
              variant="outline"
              className="w-full"
              onClick={() => {
                setPicking(false)
                setCreating(true)
              }}
            >
              <Plus className="size-3.5" /> {catalogSeries ? `New series “${catalogSeries}”` : "Create new series"}
            </Button>
          </div>
        </DialogContent>
      </Dialog>

      <CreateSeriesDialog
        open={creating}
        onOpenChange={setCreating}
        defaultKind={kind}
        initialTitle={catalogSeries}
        initialItemId={entity.id}
      />
    </section>
  )
}
