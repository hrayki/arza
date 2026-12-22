import { ExternalLink } from "lucide-react"
import { useState, type ReactNode } from "react"
import type { TitleEntity } from "@/api/schema"
import { fullDay } from "@/lib/dates"
import { Progress } from "./bits"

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

export function PageProgress({
  page: current,
  pages: total = 0,
  onChange,
  children,
}: {
  page: number
  pages?: number
  onChange: (page: number) => void
  children?: ReactNode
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
    <>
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
          className="-mx-1 [appearance:textfield] rounded-md bg-transparent px-1 font-serif text-[32px] leading-[1.2] max-md:min-h-11 font-medium tabular-nums lining-nums outline-none placeholder:text-muted-foreground/40 hover:bg-accent/60 focus:bg-accent/60 [&::-webkit-inner-spin-button]:appearance-none"
        />
        {total > 0 && <span className="text-sm text-muted-foreground tabular-nums">of {total}</span>}
        {pct !== null && pct > 0 && <span className="text-sm text-muted-foreground tabular-nums">· {pct}%</span>}
        <div className="ml-auto self-center">{children}</div>
      </div>
      {total > 0 && <Progress done={current} total={total} className="mt-3 h-1.5" />}
    </>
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
        latest_episode && `latest ${fullDay(latest_episode)}`,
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
          className="inline-flex h-8 items-center gap-1.5 rounded-md border px-2.5 text-[13px] hover:bg-accent max-md:h-11 max-md:px-3.5"
        >
          {label} <ExternalLink className="size-3.5 text-muted-foreground" />
        </a>
      ))}
    </div>
  )
}

const isWebAddress = (href?: string) => /^https?:$/.test(URL.parse(href ?? "")?.protocol ?? "")
