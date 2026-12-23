import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { ChevronRight, RotateCcw } from "lucide-react"
import { useMemo, useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { keys, refresh } from "@/api/keys"
import type { Action, Activity } from "@/api/schema"
import { More } from "@/components/more"
import { ByAI, Page, PageHeader } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { dayInWords, timeOf, ymd } from "@/lib/dates"
import { useOpenEntity } from "@/lib/open-entity"
import { lookOf } from "@/lib/type-icon"
import { cn, plural } from "@/lib/utils"
import { sayActivity } from "./said"

const pageSize = 50

type Show = "all" | "ai" | "deleted"

const shows = [
  ["all", "Everything"],
  ["ai", "By an AI"],
  ["deleted", "Deleted"],
] as const

const asks: Record<Show, { by?: "client"; action?: "deleted" }> = { all: {}, ai: { by: "client" }, deleted: { action: "deleted" } }

const undoable: Action[] = ["created", "updated", "deleted", "linked", "unlinked"]

const canUndo = (a: Activity) => a.changes.type === "settings" || (!!a.entity_id && undoable.includes(a.action))

type Thing = { key: string; acts: Activity[] }
type Many = { key: string; alike: Activity[] }
type Day = { day: string; rows: (Thing | Many)[] }

const enoughAlike = 4

const who = (a: Activity) => `${a.actor_kind} ${a.actor_id}`

function arrange(list: Activity[]): Day[] {
  const days: Day[] = []
  const things = new Map<string, Thing>()
  for (const a of list) {
    const day = ymd(a.created_at)
    let last = days.at(-1)
    if (last?.day !== day) {
      last = { day, rows: [] }
      days.push(last)
      things.clear()
    }
    const key = `${a.entity_id ?? a.id} ${who(a)}`
    const known = things.get(key)
    if (known) {
      known.acts.push(a)
      continue
    }
    const thing = { key: a.id, acts: [a] }
    things.set(key, thing)
    last.rows.push(thing)
  }
  return days.map(({ day, rows }) => ({ day, rows: together(rows) }))
}

function together(rows: Day["rows"]): Day["rows"] {
  const out: Day["rows"] = []
  let run: Thing[] = []
  const kind = ({ acts: [a, more] }: Thing) =>
    more || a.undone_at || a.action === "updated" ? undefined : `${a.action} ${a.changes.type} ${who(a)}`
  const end = () => {
    if (run.length < enoughAlike) out.push(...run)
    else out.push({ key: run[0].key, alike: run.map((t) => t.acts[0]) })
    run = []
  }
  for (const row of rows) {
    if (!("acts" in row)) continue
    if (run.length && (!kind(row) || kind(row) !== kind(run[0]))) end()
    run.push(row)
    if (!kind(row)) end()
  }
  end()
  return out
}

export function ActivityPage() {
  const { show = "all" } = useSearch({ from: "/app/activity" })
  const navigate = useNavigate()
  const { data, hasNextPage, fetchNextPage, isFetchingNextPage } = useInfiniteQuery({
    queryKey: [...keys.activity, "recent", show],
    initialPageParam: 0,
    queryFn: ({ pageParam }) =>
      unwrap(api.GET("/api/v1/activity", { params: { query: { limit: pageSize, offset: pageParam, ...asks[show] } } })),
    getNextPageParam: (last, pages) => (last.length < pageSize ? undefined : pages.length * pageSize),
  })
  const days = useMemo(() => arrange(data?.pages.flat() ?? []), [data])

  return (
    <Page>
      <PageHeader
        title="Recent activity"
        tabs={{
          value: show,
          options: shows,
          onChange: (to: Show) => void navigate({ to: "/activity", search: to === "all" ? {} : { show: to } }),
        }}
      />
      <div className="max-w-4xl">
        {data && days.length === 0 && <Nothing show={show} />}
        {days.map(({ day, rows }) => (
          <section key={day} className="mb-8">
            <h2 className="mb-1 text-[13px] text-muted-foreground">{dayInWords(day)}</h2>
            <ul className="divide-y">
              {rows.map((row) =>
                "acts" in row ? <ThingRow key={row.key} acts={row.acts} /> : <ManyRow key={row.key} alike={row.alike} />,
              )}
            </ul>
          </section>
        ))}
        {hasNextPage && <More waits={isFetchingNextPage} load={() => void fetchNextPage()} />}
      </div>
    </Page>
  )
}

function Nothing({ show }: { show: Show }) {
  if (show === "ai")
    return (
      <Teach
        title="No AI has done anything here yet"
        actions={
          <Button size="sm" variant="outline" asChild>
            <Link to="/settings" search={{ at: "connect" }}>
              Connect an AI
            </Link>
          </Button>
        }
      >
        Everything an AI you connect reads from the web, adds or changes shows up here, and can be undone.
      </Teach>
    )
  return (
    <Teach title={show === "deleted" ? "Nothing deleted" : "Nothing has changed yet"}>
      {show === "deleted"
        ? "What you delete stays here for 30 days, so you can bring it back."
        : "What you and your AI add, change and delete shows up here, and can be undone."}
    </Teach>
  )
}

const By = ({ a }: { a: Activity }) =>
  a.actor_kind === "user" ? null : <ByAI>{a.actor_kind === "client" ? a.actor_label || "An AI" : "Arza"}</ByAI>

function ThingRow({ acts }: { acts: Activity[] }) {
  const open = useOpenEntity()
  const [a] = acts
  const { icon: Icon, color } = lookOf(a.changes.type)
  const gone = a.action === "deleted" ? !a.undone_at : a.action === "created" && !!a.undone_at
  const title = <span className={cn("min-w-0", a.action === "fetched" ? "break-all" : "truncate")}>{a.changes.title || "Untitled"}</span>
  return (
    <li className="flex gap-3 py-2">
      <Icon className="mt-1 size-4 shrink-0" style={{ color }} />
      <div className="min-w-0 flex-1">
        <div className="flex min-h-6 min-w-0 items-center gap-2.5 text-[15px]">
          {gone || !a.entity_id ? (
            title
          ) : (
            <button
              onClick={() => void open(a.entity_id!)}
              className="relative flex min-w-0 text-left hover:underline max-md:before:absolute max-md:before:inset-x-0 max-md:before:-inset-y-3"
            >
              {title}
            </button>
          )}
          <By a={a} />
        </div>
        {acts.map((act, i) => (
          <ActRow key={act.id} a={act} fixed={gone && i > 0} />
        ))}
      </div>
    </li>
  )
}

function ActRow({ a, named, fixed }: { a: Activity; named?: boolean; fixed?: boolean }) {
  const qc = useQueryClient()
  const undo = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/activity/{id}/undo", { params: { path: { id: a.id } } })),
    onSuccess: () => {
      refresh(qc, a.changes.type)
      if (a.entity_id) void qc.invalidateQueries({ queryKey: keys.entity(a.entity_id) })
      toast.success(a.action === "deleted" ? "Restored" : "Undone")
    },
  })
  const said = named ? a.changes.title || "Untitled" : sayActivity(a)
  const back = a.action === "deleted" ? "Restore" : "Undo"
  return (
    <div className="group flex min-h-7 items-center gap-3 text-[13px] text-muted-foreground max-md:min-h-9">
      <time dateTime={a.created_at} className="w-9 shrink-0 tabular-nums">
        {timeOf(a.created_at)}
      </time>
      <span className={cn("min-w-0 truncate max-md:flex-1 max-md:whitespace-normal", a.undone_at && "line-through")} title={said}>
        {said}
      </span>
      {!fixed &&
        canUndo(a) &&
        (a.undone_at ? (
          <span className="shrink-0">{a.action === "deleted" ? "Restored" : "Undone"}</span>
        ) : (
          <button
            disabled={undo.isPending}
            onClick={() => undo.mutate()}
            aria-label={`${back}: ${a.changes.title || "Untitled"}, ${said}`}
            className={cn(
              "relative flex h-7 shrink-0 items-center gap-1.5 rounded-md px-2 text-foreground hover:bg-accent disabled:opacity-50 max-md:before:absolute max-md:before:-inset-y-2 max-md:before:inset-x-0",
              a.action !== "deleted" && "md:opacity-0 md:group-hover:opacity-100 md:focus-visible:opacity-100",
            )}
          >
            <RotateCcw className="size-3.5" />
            {back}
          </button>
        ))}
    </div>
  )
}

function ManyRow({ alike }: { alike: Activity[] }) {
  const [open, setOpen] = useState(false)
  const [a] = alike
  const { icon: Icon, color, name } = lookOf(a.changes.type)
  const says = sayActivity(a)
  const things = plural(alike.length, name.toLowerCase(), name === "Series" ? "series" : undefined)
  return (
    <li className="py-2">
      <button onClick={() => setOpen(!open)} aria-expanded={open} className="flex w-full items-start gap-3 text-left max-md:min-h-11">
        <Icon className="mt-1 size-4 shrink-0" style={{ color }} />
        <span className="min-w-0 flex-1">
          <span className="flex min-h-6 items-center gap-2.5 text-[15px]">
            {a.action === "fetched" ? `Read ${plural(alike.length, "page")}` : `${says.split(" ")[0]} ${things}`}
            <By a={a} />
            <ChevronRight className={cn("size-4 text-muted-foreground", open && "rotate-90")} />
          </span>
          {!open && (
            <span className="block truncate text-[13px] text-muted-foreground">
              <time className="mr-3 inline-block w-9 tabular-nums">{timeOf(a.created_at)}</time>
              {alike
                .slice(0, 6)
                .map((x) => x.changes.title || "Untitled")
                .join(", ")}
            </span>
          )}
        </span>
      </button>
      {open && (
        <div className="pl-7">
          {alike.map((act) => (
            <ActRow key={act.id} a={act} named />
          ))}
        </div>
      )}
    </li>
  )
}
