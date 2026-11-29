import { Link } from "@tanstack/react-router"
import { format, parseISO } from "date-fns"
import { useState } from "react"
import { type Entity } from "@/api/client"
import { Fact } from "@/components/detail"
import { inlineField } from "@/components/page"
import { cn } from "@/lib/utils"
import { Poster, Progress } from "./bits"
import { mediaMeta, useLibrary, type MediaKind } from "./api"

const md = mediaMeta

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

export function PageProgress({ page, pages, onChange }: { page: unknown; pages: unknown; onChange: (page: number) => void }) {
  const current = typeof page === "number" ? page : 0
  const total = typeof pages === "number" ? pages : 0
  const [draft, setDraft] = useState(String(current || ""))
  const commit = () => {
    const n = Math.max(0, Math.round(Number(draft) || 0))
    if (n !== current) onChange(n)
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
          onChange={(e) => setDraft(e.target.value)}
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

export function PageCell({ pages, onChange }: { pages: unknown; onChange: (page: number) => void }) {
  const [draft, setDraft] = useState("")
  return (
    <Fact label={typeof pages === "number" && pages > 0 ? `Page, of ${pages}` : "Page"}>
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

/** A description from a catalog as plain text: its markdown marks and footnote links taken out. */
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

export function kindFacts(e: Entity): (string | null)[] {
  const m = (k: string) => md(e, k)
  switch (e.type) {
    case "album":
      return [(m("album_type") as string) || null, m("track_count") ? `${m("track_count")} tracks` : null, (m("label") as string) || null]
    case "podcast":
      return [
        m("episode_count") ? `${m("episode_count")} episodes` : null,
        m("language") ? languageName(String(m("language")).slice(0, 2)) : null,
        m("latest_episode") ? `latest ${format(parseISO(String(m("latest_episode"))), "MMM d, yyyy")}` : null,
      ]
    case "article":
      return [(m("site") as string) || null, m("reading_minutes") ? `${m("reading_minutes")} min read` : null]
  }
  return []
}

export function ExternalLinks({ entity }: { entity: Entity }) {
  const links: [string, string][] = []
  const m = (k: string) => md(entity, k)
  if (entity.type === "article" && typeof m("url") === "string") links.push(["Open article", m("url") as string])
  if ((entity.type === "movie" || entity.type === "game") && typeof m("wikipedia") === "string" && m("wikipedia"))
    links.push(["On Wikipedia", m("wikipedia") as string])
  if (entity.type === "game" && typeof m("steam_app_id") === "string" && m("steam_app_id"))
    links.push(["On Steam", `https://store.steampowered.com/app/${m("steam_app_id")}`])
  if (entity.type === "podcast" && typeof m("website") === "string" && m("website")) links.push(["Website", m("website") as string])
  if (entity.type === "album" && typeof m("musicbrainz_id") === "string")
    links.push(["On MusicBrainz", `https://musicbrainz.org/release-group/${m("musicbrainz_id")}`])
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

const releasedOn = (e: { metadata?: unknown }) => String(md(e, "released") || md(e, "year") || "")

export function SeriesLine({ entity }: { entity: Entity }) {
  const series = md(entity, "series")
  const seriesId = md(entity, "series_id")
  const { data: items = [] } = useLibrary(entity.type as MediaKind)
  if (typeof series !== "string" || !series || !seriesId) return null
  const others = items
    .filter((it) => it.id !== entity.id && md(it, "series_id") === seriesId)
    .sort((a, b) => releasedOn(a).localeCompare(releasedOn(b)))
  if (!others.length) return null
  return (
    <section className="mt-10">
      <h2 className="mb-3 text-sm font-semibold">Part of {series}</h2>
      <ul className="space-y-1.5">
        {others.map((it) => (
          <li key={it.id} className="flex items-center gap-2 text-sm">
            <Link to="/library/$id" params={{ id: it.id }} className="flex min-w-0 items-center gap-1.5 font-medium hover:underline">
              <Poster src={md(it, "thumb")} title={it.title} kind={it.type} className="w-4 shrink-0" />
              <span className="truncate">{it.title}</span>
            </Link>
            {Boolean(md(it, "year")) && <span className="shrink-0 text-xs text-muted-foreground">{String(md(it, "year"))}</span>}
          </li>
        ))}
      </ul>
    </section>
  )
}

type Track = { n?: string; title: string; ms?: number }

export function Tracklist({ entity }: { entity: Entity }) {
  const tracks = (md(entity, "tracks") as Track[] | undefined) ?? []
  const [open, setOpen] = useState(false)
  if (!tracks.length) return null
  const shown = open ? tracks : tracks.slice(0, 8)
  const time = (ms?: number) => (ms ? `${Math.floor(ms / 60000)}:${String(Math.round((ms % 60000) / 1000)).padStart(2, "0")}` : "")
  return (
    <section className="mt-10">
      <h2 className="mb-3 text-sm font-semibold">Tracks · {tracks.length}</h2>
      <ol className="divide-y rounded-xl border">
        {shown.map((t, i) => (
          <li key={i} className="flex items-baseline gap-3 px-3 py-1.5 text-sm">
            <span className="w-6 shrink-0 text-right text-xs text-muted-foreground tabular-nums">{t.n ?? i + 1}</span>
            <span className="min-w-0 flex-1 truncate">{t.title}</span>
            <span className="text-xs text-muted-foreground tabular-nums">{time(t.ms)}</span>
          </li>
        ))}
      </ol>
      {tracks.length > 8 && (
        <button onClick={() => setOpen(!open)} className="mt-2 text-xs text-muted-foreground hover:text-foreground">
          {open ? "Show fewer" : `Show all ${tracks.length}`}
        </button>
      )}
    </section>
  )
}
