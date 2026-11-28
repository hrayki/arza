import { Link } from "@tanstack/react-router"
import { Link2, Plus, X } from "lucide-react"
import { useEffect, useState } from "react"
import type { Entity, EntitySummary } from "@/api/client"
import { searchEntities } from "@/api/hooks"
import { Button } from "@/components/ui/button"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Select } from "@/components/ui/select"
import { mediaMeta, RELATION_TYPES, useLink, useRelations, useUnlink, type RelatedWork } from "./api"

const MEDIA = ["movie", "show", "book"]
const kindLabel: Record<string, string> = { movie: "Movie", show: "Show", book: "Book" }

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
export function languageName(code?: string) {
  if (!code) return ""
  try {
    return new Intl.DisplayNames(["en"], { type: "language" }).of(marc[code] ?? code) ?? code
  } catch {
    return code
  }
}

function PickEntity({
  types,
  exclude,
  placeholder,
  onPick,
  onCreate,
  children,
}: {
  types: string[]
  exclude?: string[]
  placeholder: string
  onPick: (e: EntitySummary) => void
  onCreate?: (title: string) => void
  children: React.ReactNode
}) {
  const [open, setOpen] = useState(false)
  const [q, setQ] = useState("")
  const [results, setResults] = useState<EntitySummary[]>([])
  useEffect(() => {
    if (!open) return
    let live = true
    const t = setTimeout(() => {
      searchEntities(q, types, 12).then((r) => live && setResults(r.filter((x) => !exclude?.includes(x.id))))
    }, 150)
    return () => {
      live = false
      clearTimeout(t)
    }
  }, [q, open, types, exclude])
  const pick = (fn: () => void) => {
    fn()
    setOpen(false)
    setQ("")
  }
  const exact = results.some((r) => r.title.toLowerCase() === q.trim().toLowerCase())
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{children}</PopoverTrigger>
      <PopoverContent className="w-72 p-1.5" align="start">
        <input
          autoFocus
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder={placeholder}
          className="mb-1 h-8 w-full rounded-md border bg-transparent px-2 text-sm outline-none"
        />
        <ul className="max-h-64 overflow-y-auto">
          {results.map((r) => (
            <li key={r.id}>
              <button
                onClick={() => pick(() => onPick(r))}
                className="flex w-full items-baseline gap-2 rounded-[3px] px-2 py-1.5 text-left text-sm hover:bg-accent"
              >
                <span className="truncate">{r.title}</span>
                <span className="ml-auto shrink-0 text-xs text-muted-foreground">{kindLabel[r.type] ?? r.type}</span>
              </button>
            </li>
          ))}
          {onCreate && q.trim() && !exact && (
            <li>
              <button
                onClick={() => pick(() => onCreate(q.trim()))}
                className="flex w-full items-center gap-2 rounded-[3px] px-2 py-1.5 text-left text-sm hover:bg-accent"
              >
                <Plus className="size-3.5" />
                Create “{q.trim()}”
              </button>
            </li>
          )}
          {results.length === 0 && !(onCreate && q.trim()) && (
            <li className="px-2 py-1.5 text-xs text-muted-foreground">Nothing found in your library.</li>
          )}
        </ul>
      </PopoverContent>
    </Popover>
  )
}

function readingOf(r: RelatedWork) {
  const t = RELATION_TYPES.find((x) => x.id === r.type)
  if (!t) return r.type
  return r.direction === "outgoing" ? t.out : t.in
}

export function WorkLinks({ entity }: { entity: Entity }) {
  const { data: related = [] } = useRelations(entity.id)
  const link = useLink()
  const unlink = useUnlink()
  const [relation, setRelation] = useState<{ id: string; incoming: boolean }>({ id: "adaptation_of", incoming: false })
  const [adding, setAdding] = useState(false)

  const relate = (other: string) =>
    link.mutate(
      relation.incoming
        ? { source_id: other, target_id: entity.id, type: relation.id }
        : { source_id: entity.id, target_id: other, type: relation.id },
    )

  if (related.length === 0 && !adding)
    return (
      <button
        onClick={() => setAdding(true)}
        className="mt-10 flex items-center gap-1 rounded-full border border-dashed px-2.5 py-0.5 text-xs text-muted-foreground hover:border-solid hover:text-foreground"
      >
        <Plus className="size-3" /> Related title
      </button>
    )

  return (
    <section className="mt-10">
      <h2 className="mb-3 text-sm font-semibold">Related</h2>
      {related.length > 0 && (
        <ul className="mb-3 space-y-1.5">
          {related.map((r) => (
            <li key={r.id} className="group flex items-center gap-2 text-sm">
              <Link2 className="size-3.5 text-muted-foreground" />
              <span className="text-muted-foreground">{readingOf(r)}</span>
              <Link to="/library/$id" params={{ id: r.other_id }} className="flex items-center gap-1.5 font-medium hover:underline">
                {typeof mediaMeta(r, "thumb") === "string" && (
                  <img
                    src={String(mediaMeta(r, "thumb"))}
                    alt=""
                    referrerPolicy="no-referrer"
                    className="h-6 w-4 rounded-[3px] object-cover"
                  />
                )}
                {r.title}
              </Link>
              <span className="text-xs text-muted-foreground">
                {kindLabel[r.other_type]}
                {mediaMeta(r, "year") ? ` · ${mediaMeta(r, "year")}` : ""}
              </span>
              <RemoveButton onClick={() => unlink.mutate(r)} />
            </li>
          ))}
        </ul>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex items-center">
          <Select
            value={`${relation.id}:${relation.incoming ? "in" : "out"}`}
            onChange={(v) => {
              const [id, dir] = v.split(":")
              setRelation({ id, incoming: dir === "in" })
            }}
            size="sm"
            className="h-7 rounded-r-none text-xs"
            aria-label="Relation"
            options={RELATION_TYPES.flatMap((t) => [
              { value: `${t.id}:out`, label: `${t.out}…` },
              { value: `${t.id}:in`, label: `${t.in}…` },
            ])}
          />
          <PickEntity
            types={MEDIA}
            exclude={[entity.id, ...related.map((r) => r.other_id)]}
            placeholder="Find a movie, show or book…"
            onPick={(o) => relate(o.id)}
          >
            <Button size="sm" variant="outline" className="h-7 rounded-l-none border-l-0 text-xs">
              <Plus className="size-3.5" />
              Relate
            </Button>
          </PickEntity>
        </div>
      </div>
    </section>
  )
}

function RemoveButton({ onClick }: { onClick: () => void }) {
  return (
    <button
      title="Remove"
      onClick={onClick}
      className="rounded-[3px] p-0.5 text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-accent hover:text-foreground"
    >
      <X className="size-3.5" />
    </button>
  )
}
