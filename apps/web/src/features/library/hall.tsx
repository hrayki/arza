import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { api, unwrap, type EntitySummary } from "@/api/client"
import { Page, PageHeader } from "@/components/page"
import { fileUrl } from "@/features/files/api"
import { COLLECTIONS, isCollection } from "@/features/people/kinds"
import { useOpenEntity } from "@/lib/open-entity"
import { cn } from "@/lib/utils"
import { mediaMeta, statusLabel } from "./api"
import { Poster } from "./bits"
import { MEDIA_KINDS } from "./kinds"
import { useLibraryTypes, useShownTypes, type LibraryEntry } from "./library-types"

type Entity = EntitySummary & { body?: string }

const isMedia = (t: string) => (MEDIA_KINDS as string[]).includes(t)
const lately = [...MEDIA_KINDS, "recipe", "note"] as string[]

const shelf = async (types: string[], limit: number): Promise<Entity[]> =>
  (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: types.join(","), limit } } }))) ?? []

const withBody = (e: Entity): Promise<Entity> =>
  e.type === "note"
    ? unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: e.id } } })).then(
        (r) => ({ ...e, body: r.entity.body }),
        () => e,
      )
    : Promise.resolve(e)

async function shelves(kinds: string[]): Promise<Record<string, Entity[]>> {
  const res = await Promise.all([shelf(lately, 14).then((l) => Promise.all(l.map(withBody))), ...kinds.map((k) => shelf([k], 12))])
  return Object.fromEntries(["lately", ...kinds].map((k, i) => [k, res[i] ?? []]))
}

function subtitle(e: Entity): string {
  const p = props(e)
  if (isMedia(e.type)) {
    const authors = (mediaMeta(e, "authors") as string[] | undefined) ?? []
    return [authors.slice(0, 2).join(", "), mediaMeta(e, "year")].filter(Boolean).join(" · ")
  }
  if (isCollection(e.type)) return COLLECTIONS[e.type].subtitle(p, () => undefined)
  if (e.type === "file") return String(mediaMeta(e, "kind") ?? "").replace(/^./, (c) => c.toUpperCase())
  return (e.body ?? "")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\n\s*(?:[-*+]|\d+\.)\s+/g, " · ")
    .replace(/^\s*(?:[-*+]|\d+\.)\s+/, "")
    .replace(/[#*_>`]/g, "")
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, 120)
}

/** The library's front: what came in lately, whatever its kind, then a shelf for each kind you keep. */
export function LibraryHall() {
  const shown = useShownTypes()
  const known = useLibraryTypes().isSuccess
  const kinds = shown.map((k) => k.kind)
  const { data } = useQuery({
    queryKey: ["hall", ...kinds],
    queryFn: () => shelves(kinds),
    enabled: known,
    staleTime: 30_000,
    placeholderData: keepPreviousData,
  })
  const recent = data?.lately
  return (
    <Page>
      <PageHeader title="Library" />
      <div className="max-w-[70rem]">
        {recent?.length === 0 ? <Empty /> : <Shelf title="Lately" note="what came in, and what you touched" items={recent} />}
        {shelved(shown, data).map((k) => (
          <Shelf key={k.kind} title={k.label} to={k.path} items={k.items} />
        ))}
      </div>
    </Page>
  )
}

// The shelves under Lately: one for each kind that holds something, movies and shows on one as they are in the list.
function shelved(shown: LibraryEntry[], data?: Record<string, Entity[]>) {
  const both = shown.some((k) => k.kind === "movie") && shown.some((k) => k.kind === "show")
  return shown.flatMap((k) => {
    if (both && k.kind === "show") return []
    const merged = both && k.kind === "movie"
    const items = merged
      ? [...(data?.movie ?? []), ...(data?.show ?? [])].sort((a, b) => b.updated_at.localeCompare(a.updated_at))
      : (data?.[k.kind] ?? [])
    return items.length ? [{ kind: k.kind, label: merged ? "Movies & shows" : k.label, path: k.path, items }] : []
  })
}

// An empty library: the shelves are there, waiting for what's told to Arza.
function Empty() {
  return (
    <>
      <p className="mt-5 max-w-2xl font-serif text-[24px] leading-snug text-pretty text-ink-2 max-md:text-[20px]">
        Nothing kept yet. Tell Arza what you've watched and read, and it lands here.
      </p>
      {[
        ["Films", "w-28 aspect-[2/3] rounded-[3px]", 6],
        ["Books", "w-[6.5rem] aspect-[5/8] rounded-[2px_5px_5px_2px]", 6],
      ].map(([title, shape, n]) => (
        <section key={title as string} className="mt-9 max-md:mt-7" aria-hidden="true">
          <h2 className="font-serif text-2xl leading-none font-medium text-faint">{title}</h2>
          <div className="mt-4 flex items-end gap-5 overflow-hidden">
            {Array.from({ length: n as number }, (_, i) => (
              <span
                key={i}
                className={cn("shrink-0 border border-dashed border-rule-2", shape as string)}
                style={{ opacity: 1 - i * 0.15 }}
              />
            ))}
          </div>
        </section>
      ))}
    </>
  )
}

function Shelf({ title, note, to, items }: { title: string; note?: string; to?: string; items?: Entity[] }) {
  return (
    <section className="mt-9 first:mt-0 max-md:mt-7">
      <div className="flex items-baseline gap-3">
        <h2 className="font-serif text-2xl leading-none font-medium">{title}</h2>
        {note && <span className="text-[13px] text-muted-foreground max-md:hidden">{note}</span>}
        {to && (
          <Link to={to as "/library/movies"} className="ml-auto text-[13px] font-medium text-muted-foreground hover:text-foreground">
            All {title.toLowerCase()}
          </Link>
        )}
      </div>
      <div className="-mx-10 mt-4 flex items-end gap-5 overflow-x-auto px-10 pb-2 [scrollbar-width:none] max-md:-mx-4 max-md:gap-4 max-md:px-4">
        {items ? items.map((e) => <Thing key={e.id} e={e} />) : <div className="h-44 w-full animate-pulse rounded-xl bg-muted/50" />}
      </div>
    </section>
  )
}

const props = (e: Entity) => (e.properties ?? {}) as Record<string, unknown>

// One thing on a shelf, in the shape of what it is: a cover, a round portrait, a leaf of paper.
function Thing({ e }: { e: Entity }) {
  const open = useOpenEntity()
  const p = props(e)
  const state = isMedia(e.type) && typeof p.status === "string" ? statusLabel(p.status, e.type) : subtitle(e)
  return (
    <button
      onClick={() => open(e)}
      title={e.title}
      className={cn("group flex shrink-0 flex-col text-left", e.type === "note" ? "w-32" : "w-28")}
    >
      {isMedia(e.type) || (e.type === "recipe" && typeof p.image !== "string") ? (
        <Poster
          src={mediaMeta(e, "thumb")}
          title={e.title}
          kind={e.type === "recipe" ? "album" : e.type}
          className="w-full shadow-[0_6px_16px_rgb(40_25_10/0.16)] transition group-hover:-translate-y-0.5"
        />
      ) : e.type === "note" ? (
        <span className="block h-40 w-full overflow-hidden rounded-[3px] border bg-card p-3.5 shadow-[0_6px_16px_rgb(40_25_10/0.07)]">
          <span className="line-clamp-3 font-serif text-[16px] leading-[1.15] font-medium">{e.title || "Untitled"}</span>
          <span className="mt-2 line-clamp-4 text-[12px] leading-normal text-muted-foreground">{subtitle(e)}</span>
        </span>
      ) : e.type === "recipe" && typeof p.image === "string" ? (
        <img
          src={p.image}
          alt=""
          referrerPolicy="no-referrer"
          className="aspect-square w-full rounded-md object-cover shadow-[0_6px_16px_rgb(40_25_10/0.16)]"
        />
      ) : e.type === "file" && mediaMeta(e, "thumb") ? (
        <img
          src={fileUrl(e.id, "thumb")}
          alt=""
          className="aspect-square w-full rounded-md object-cover shadow-[0_6px_16px_rgb(40_25_10/0.16)]"
        />
      ) : (
        <Tondo name={e.title} kind={e.type} />
      )}
      <span className="mt-2.5 block w-full truncate font-serif text-[16px] leading-tight font-medium italic">{e.title || "Untitled"}</span>
      {e.type !== "note" && state && <span className="mt-0.5 block w-full truncate text-[13px] text-muted-foreground">{state}</span>}
    </button>
  )
}

const pigments = ["madder", "azurite", "earth", "ochre", "tyrian"] as const

function Tondo({ name, kind }: { name: string; kind: string }) {
  let h = 0
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0
  const c = pigments[h % pigments.length]
  const Icon = isCollection(kind) ? COLLECTIONS[kind].icon : undefined
  const initials =
    name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((w) => w[0]!.toUpperCase())
      .join("") || "?"
  return (
    <span className="flex w-full justify-center p-1.5">
      <span
        className="flex aspect-square w-full items-center justify-center rounded-full font-serif text-2xl font-medium shadow-[0_0_0_1px_var(--rule-2),0_0_0_4px_var(--card),0_0_0_5px_var(--rule-2)]"
        style={{ background: `var(--${c}-soft)`, color: `var(--${c})` }}
      >
        {!Icon ? initials : <Icon className="size-7" />}
      </span>
    </span>
  )
}
