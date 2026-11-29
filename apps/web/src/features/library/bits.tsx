import { Check, ChevronDown } from "lucide-react"
import { Fragment, useState } from "react"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { cn } from "@/lib/utils"
import { STATUSES, statusLabel } from "./api"
import { kindInfo } from "./kinds"

type StatusOption = { readonly id: string; readonly label: string; readonly auto?: boolean }

const soft = ["madder", "azurite", "earth", "ochre", "tyrian", "rubric"]

// A soft tint for a picture-less card, the same for every card of a site: one of the pigments picked by the name, so
// a shelf of made covers isn't mostly one colour.
const pigments = ["#a8506a", "#b8862b", "#3e6a9e", "#5b7a57", "#2a241e", "#b93e27", "#66023c", "#6e4a1e"]

function madeCover(title: string) {
  let h = 0
  for (const c of title) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return { colour: pigments[h % pigments.length], motif: (h >>> 3) % 3 }
}

function tint(s: string) {
  let h = 0
  for (const c of s) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return `color-mix(in oklab, var(--${soft[h % soft.length]}) 20%, var(--card))`
}

export function Poster({
  src,
  title,
  kind,
  site,
  className,
  style,
}: {
  src?: unknown
  title: string
  kind: string
  site?: string
  className?: string
  style?: React.CSSProperties
}) {
  const [failed, setFailed] = useState(false)
  const { shape } = kindInfo(kind)
  if (site && !(typeof src === "string" && src && !failed)) {
    return (
      <div
        className={cn("relative flex items-center justify-center overflow-hidden rounded-md p-3 text-center", shape, className)}
        style={{ ...style, background: tint(site) }}
      >
        <span className="line-clamp-2 text-lg font-semibold tracking-tight text-foreground/70">{site}</span>
      </div>
    )
  }
  const pic = typeof src === "string" && src && !failed
  const made = madeCover(title)
  return (
    <div
      className={cn(
        "@container relative overflow-hidden rounded-[3px] bg-muted outline-1 -outline-offset-1 outline-black/10 dark:outline-white/10",
        shape,
        className,
      )}
      style={pic ? style : { ...style, background: made.colour }}
    >
      {pic ? (
        <img
          src={src}
          alt=""
          loading="lazy"
          referrerPolicy="no-referrer"
          onError={() => setFailed(true)}
          className="absolute inset-0 size-full object-cover"
        />
      ) : (
        // A cover made from the title, in the pigment its name picks, until the real one is found.
        <div className="absolute inset-0 flex flex-col justify-end p-[9cqw] text-left text-white">
          <span className="absolute inset-0 bg-linear-105 from-white/10 via-transparent via-30% to-black/10" />
          {made.motif === 0 ? (
            <span className="absolute inset-x-[14%] top-[9%] h-[52%] rounded-t-full bg-white/15" />
          ) : made.motif === 1 ? (
            <span className="absolute top-[13%] left-[24%] aspect-square w-[52%] rounded-full bg-white/15" />
          ) : (
            <span className="absolute inset-x-0 top-[20%] h-[26%] bg-black/15" />
          )}
          {kind === "book" && <span className="absolute inset-y-0 left-[4.5%] w-px bg-black/25" />}
          <span className="relative line-clamp-4 font-serif text-[clamp(9px,12cqw,19px)] leading-[1.05] font-medium text-balance @max-[4rem]:hidden">
            {title}
          </span>
        </div>
      )}
    </div>
  )
}

const statusColor: Record<string, string> = {
  want: "bg-azurite",
  in_progress: "bg-ochre",
  done: "bg-earth",
  dropped: "bg-faint",
}

export function StatusDot({ status }: { status: unknown }) {
  return <span className={cn("inline-block size-2 shrink-0 rounded-full", statusColor[status as string] ?? "bg-border")} />
}

export function StatusPicker({
  value,
  onChange,
  options = STATUSES,
  className,
}: {
  value: unknown
  onChange: (status: string) => void
  options?: readonly StatusOption[]
  className?: string
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className={cn("flex h-9 items-center gap-2 rounded-md border px-3 text-sm hover:bg-accent", className)}>
          <StatusDot status={value} />
          {options.find((o) => o.id === value)?.label ?? statusLabel(value)}
          <ChevronDown className="ml-auto size-3.5 opacity-50" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start">
        {options.map(
          (s) =>
            (!s.auto || value === s.id) && (
              <Fragment key={s.id}>
                {s.id === "dropped" && <DropdownMenuSeparator />}
                <DropdownMenuItem onSelect={() => onChange(s.id)}>
                  <StatusDot status={s.id} />
                  {s.label}
                  {value === s.id && <Check className="ml-auto size-3.5" />}
                </DropdownMenuItem>
              </Fragment>
            ),
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function Progress({ done, total, className }: { done: number; total: number; className?: string }) {
  const pct = total > 0 ? Math.min(100, Math.round((done / total) * 100)) : 0
  return (
    <div className={cn("h-1 overflow-hidden rounded-full bg-muted", className)}>
      <div className={cn("h-full rounded-full", pct === 100 ? "bg-emerald-500" : "bg-foreground/70")} style={{ width: `${pct}%` }} />
    </div>
  )
}

const link = "underline underline-offset-2 hover:text-foreground"

function Ext({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <a href={href} target="_blank" rel="noreferrer" className={link}>
      {children}
    </a>
  )
}

export function Attribution({ className, source, kind }: { className?: string; source?: string | null; kind?: string }) {
  const cls = cn("text-xs text-muted-foreground", className)
  switch (source) {
    case "openlibrary":
      return (
        <p className={cls}>
          Book data from <Ext href="https://openlibrary.org">Open Library</Ext>, a project of the Internet Archive.
        </p>
      )
    case "musicbrainz":
      return (
        <p className={cls}>
          Music data from <Ext href="https://musicbrainz.org">MusicBrainz</Ext>, cover art from the{" "}
          <Ext href="https://coverartarchive.org">Cover Art Archive</Ext>.
        </p>
      )
    case "applepodcasts":
      return (
        <p className={cls}>
          Found with <Ext href="https://podcasts.apple.com">Apple Podcasts</Ext>; details from the show&apos;s own feed.
        </p>
      )
    case "web":
      return <p className={cls}>Title, image and reading time come from the article&apos;s own page.</p>
    case "tvmaze":
      return (
        <p className={cls}>
          TV data from <Ext href="https://www.tvmaze.com">TVmaze</Ext>, under{" "}
          <Ext href="https://creativecommons.org/licenses/by-sa/4.0/">CC BY-SA</Ext>.
        </p>
      )
    case "wikipedia":
      return (
        <p className={cls}>
          {kind === "game" ? "Game" : "Movie"} data from <Ext href="https://en.wikipedia.org">Wikipedia</Ext>, under{" "}
          <Ext href="https://creativecommons.org/licenses/by-sa/4.0/">CC BY-SA</Ext>, and{" "}
          <Ext href="https://www.wikidata.org">Wikidata</Ext>.
        </p>
      )
    case "watch":
      return (
        <>
          <Attribution className={className} source="wikipedia" />
          <Attribution className="mt-1 text-xs text-muted-foreground" source="tvmaze" />
        </>
      )
  }
  return null
}
