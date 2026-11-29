import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useParams } from "@tanstack/react-router"
import { ExternalLink, Highlighter, Loader2, X } from "lucide-react"
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react"
import { toast } from "sonner"
import { api, ApiError, unwrap, type Entity } from "@/api/client"
import { keys, useEntity } from "@/api/hooks"
import { BackLink, barButton, TopBar } from "@/components/page"
import { useBelongsTo } from "@/components/places"
import { Button } from "@/components/ui/button"
import { mediaMeta as md } from "./api"

const copyKey = (id: string) => ["article-copy", id] as const

export function ArticleReader() {
  const { id } = useParams({ from: "/app/library/$id/read" })
  useBelongsTo("/library/articles")
  const { data: entity, error } = useEntity(id)
  if (error instanceof ApiError && error.status === 404) {
    return <div className="p-10 text-sm text-muted-foreground">This article doesn’t exist (or was deleted).</div>
  }
  if (!entity) return null
  return <Reader key={entity.id} entity={entity} />
}

function Reader({ entity }: { entity: Entity }) {
  const copy = useQuery({
    queryKey: copyKey(entity.id),
    queryFn: () =>
      unwrap(api.GET("/api/v1/articles/{id}/copy", { params: { path: { id: entity.id } } })).catch((err) => {
        if (err instanceof ApiError && err.status === 404) return null
        throw err
      }),
    retry: false,
  })

  const url = md(entity, "url") as string | undefined
  const facts = [
    md(entity, "site") as string | undefined,
    ((md(entity, "authors") as string[] | undefined) ?? []).join(", "),
    md(entity, "reading_minutes") ? `${md(entity, "reading_minutes")} min read` : "",
  ].filter(Boolean)

  const bar = (
    <TopBar back={<BackLink to="/library/$id" params={{ id: entity.id }} label="Article" />}>
      {url && (
        <a href={url} target="_blank" rel="noreferrer" className={barButton} title="Open the original page">
          <ExternalLink /> <span className="max-md:hidden">Original</span>
        </a>
      )}
    </TopBar>
  )

  return (
    <div className="flex h-full flex-col">
      {bar}
      <div className="min-h-0 flex-1 overflow-y-auto" data-reader-scroll="">
        <article className="mx-auto max-w-[68ch] px-5 pt-6 pb-24">
          <h1 className="font-reading text-[32px] leading-tight font-semibold tracking-tight max-md:text-2xl">{entity.title}</h1>
          {facts.length > 0 && <p className="mt-2 text-sm text-muted-foreground">{facts.join(" · ")}</p>}
          {copy.data ? (
            <Copy entity={entity} html={copy.data.html ?? ""} />
          ) : copy.isLoading ? (
            <p className="mt-10 flex items-center gap-2 text-sm text-muted-foreground">
              <Loader2 className="size-4 animate-spin" /> Making a readable copy of the article…
            </p>
          ) : (
            <div className="mt-10 rounded-xl border border-dashed p-5 text-sm">
              <p className="font-medium">There’s no readable copy of this article.</p>
              <p className="mt-1 text-muted-foreground">
                {copy.error?.message ?? "Arza keeps one when an article is saved."} Some sites don’t let Arza read them, or show the article
                only after you sign in.
              </p>
              <div className="mt-3 flex gap-2">
                {url && (
                  <Button size="sm" variant="ghost" asChild>
                    <a href={url} target="_blank" rel="noreferrer">
                      Open the original
                    </a>
                  </Button>
                )}
              </div>
            </div>
          )}
        </article>
      </div>
    </div>
  )
}

const clean = (s: string) => s.replace(/\s+/g, " ").trim().toLowerCase()

/** The passages quoted in the notes ("> …"), which the copy marks. */
function quotesIn(body: string) {
  const out: string[] = []
  let cur: string[] = []
  for (const line of body.split("\n")) {
    const m = /^\s*>\s?(.*)$/.exec(line)
    if (m) cur.push(m[1])
    else if (cur.length) {
      out.push(cur.join(" "))
      cur = []
    }
  }
  if (cur.length) out.push(cur.join(" "))
  return out.map((q) => q.trim()).filter((q) => q.length >= 3)
}

function withoutQuote(body: string, quote: string) {
  const lines = body.split("\n")
  const out: string[] = []
  for (let i = 0; i < lines.length;) {
    if (/^\s*>/.test(lines[i])) {
      let j = i
      const block: string[] = []
      while (j < lines.length && /^\s*>/.test(lines[j])) block.push(lines[j++].replace(/^\s*>\s?/, ""))
      if (clean(block.join(" ")) === clean(quote)) {
        i = j
        while (i < lines.length && lines[i].trim() === "" && (out.length === 0 || out[out.length - 1].trim() === "")) i++
        continue
      }
      out.push(...lines.slice(i, j))
      i = j
    } else out.push(lines[i++])
  }
  return out
    .join("\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim()
}

// Marks each quote where it appears in the copy, across the elements it spans.
function markQuotes(root: HTMLElement, quotes: string[]) {
  for (const m of root.querySelectorAll("mark[data-hl]")) m.replaceWith(...m.childNodes)
  root.normalize()
  if (quotes.length === 0) return
  const nodes: Text[] = []
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  for (let n = walker.nextNode(); n; n = walker.nextNode()) nodes.push(n as Text)
  let flat = ""
  const at: [number, number][] = []
  nodes.forEach((n, ni) => {
    const t = n.data
    for (let i = 0; i < t.length; i++) {
      const ch = t[i]
      if (/\s/.test(ch)) {
        if (flat && flat[flat.length - 1] !== " ") {
          flat += " "
          at.push([ni, i])
        }
      } else {
        flat += ch.toLowerCase()
        at.push([ni, i])
      }
    }
  })
  const cuts = new Map<number, { from: number; to: number; q: number }[]>()
  quotes.forEach((quote, qi) => {
    const q = clean(quote)
    for (let s = flat.indexOf(q); s >= 0 && q; s = flat.indexOf(q, s + q.length)) {
      const [n0, o0] = at[s]
      const [n1, o1] = at[s + q.length - 1]
      for (let ni = n0; ni <= n1; ni++) {
        const from = ni === n0 ? o0 : 0
        const to = ni === n1 ? o1 + 1 : nodes[ni].data.length
        if (to > from) cuts.set(ni, [...(cuts.get(ni) ?? []), { from, to, q: qi }])
      }
    }
  })
  for (const [ni, list] of cuts) {
    for (const c of list.sort((a, b) => b.from - a.from)) {
      const node = nodes[ni]
      if (c.to > node.data.length) continue
      const tail = node.splitText(c.from)
      tail.splitText(c.to - c.from)
      const mark = document.createElement("mark")
      mark.dataset.hl = String(c.q)
      tail.replaceWith(mark)
      mark.append(tail)
    }
  }
}

function prepare(html: string) {
  return html.replace(/<img\s/gi, '<img loading="lazy" referrerpolicy="no-referrer" ').replace(/\ssrc="http:\/\//gi, ' src="https://')
}

function Copy({ entity, html }: { entity: Entity; html: string }) {
  const qc = useQueryClient()
  const root = useRef<HTMLDivElement>(null)
  const body = entity.body ?? ""
  const quotes = useMemo(() => quotesIn(body), [body])
  const [pick, setPick] = useState<{ text: string; x: number; y: number } | null>(null)
  const [picked, setPicked] = useState<{ q: number; x: number; y: number } | null>(null)
  const prepared = useMemo(() => ({ __html: prepare(html) }), [html])

  useLayoutEffect(() => {
    if (root.current) markQuotes(root.current, quotes)
  }, [quotes, prepared])

  const save = useMutation({
    mutationFn: async (next: (body: string) => string) => {
      const cur = (await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: entity.id } } }))).entity
      return unwrap(
        api.PATCH("/api/v1/entities/{id}", {
          params: { path: { id: entity.id } },
          body: { body: next(cur.body ?? ""), expected_version: cur.version },
        }),
      )
    },
    onSuccess: (e) => {
      qc.setQueryData(keys.entity(e.id), e)
    },
    onError: (e) => toast.error(e.message),
  })

  const onSelect = useCallback(() => {
    const sel = window.getSelection()
    const el = root.current
    if (!sel || sel.isCollapsed || !el || !sel.rangeCount) return setPick(null)
    const range = sel.getRangeAt(0)
    if (!el.contains(range.commonAncestorContainer)) return setPick(null)
    const text = sel.toString().replace(/\s+\n/g, "\n").trim()
    if (text.length < 3) return setPick(null)
    const r = range.getBoundingClientRect()
    const box = el.getBoundingClientRect()
    setPick({ text, x: r.left + r.width / 2 - box.left, y: r.top - box.top })
  }, [])

  useEffect(() => {
    const up = () => setTimeout(onSelect, 0)
    document.addEventListener("selectionchange", up)
    return () => document.removeEventListener("selectionchange", up)
  }, [onSelect])

  const highlight = () => {
    if (!pick) return
    const quote = pick.text
      .split(/\n+/)
      .map((l) => `> ${l.trim()}`)
      .join("\n>\n")
    save.mutate((b) => (b.trim() ? `${b.trimEnd()}\n\n${quote}\n` : `${quote}\n`), {
      onSuccess: () => toast.success("Highlighted, and added to your notes"),
    })
    window.getSelection()?.removeAllRanges()
    setPick(null)
  }

  return (
    <div className="relative">
      <div
        ref={root}
        className="article-copy font-reading mt-8"
        dangerouslySetInnerHTML={prepared}
        onClick={(e) => {
          const m = (e.target as HTMLElement).closest("mark[data-hl]") as HTMLElement | null
          if (!m || !root.current) return setPicked(null)
          const r = m.getBoundingClientRect()
          const box = root.current.getBoundingClientRect()
          setPicked({ q: Number(m.dataset.hl), x: r.left + r.width / 2 - box.left, y: r.top - box.top })
        }}
      />
      {pick && (
        <button
          onMouseDown={(e) => e.preventDefault()}
          onClick={highlight}
          style={{ left: pick.x, top: pick.y }}
          className="absolute z-10 flex -translate-x-1/2 -translate-y-[calc(100%+8px)] items-center gap-1.5 rounded-md border bg-popover px-2.5 py-1.5 text-xs font-medium shadow-md hover:bg-accent"
        >
          <Highlighter className="size-3.5" /> Highlight
        </button>
      )}
      {picked && quotes[picked.q] && (
        <button
          onClick={() => {
            save.mutate((b) => withoutQuote(b, quotes[picked.q]))
            setPicked(null)
          }}
          style={{ left: picked.x, top: picked.y }}
          className="absolute z-10 flex -translate-x-1/2 -translate-y-[calc(100%+8px)] items-center gap-1.5 rounded-md border bg-popover px-2.5 py-1.5 text-xs font-medium shadow-md hover:bg-accent"
        >
          <X className="size-3.5" /> Remove highlight
        </button>
      )}
      <p className="mt-12 border-t pt-4 text-xs text-muted-foreground">
        A copy Arza kept of the article. Select a passage to highlight it; highlights go to{" "}
        <Link to="/library/$id" params={{ id: entity.id }} className="underline underline-offset-2">
          your notes
        </Link>{" "}
        on the article.
      </p>
    </div>
  )
}
