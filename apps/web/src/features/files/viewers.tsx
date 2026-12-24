import { useInfiniteQuery } from "@tanstack/react-query"
import { ExternalLink } from "lucide-react"
import { useState } from "react"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import type { FileEntity } from "@/api/schema"
import { More } from "@/components/more"
import { Button } from "@/components/ui/button"
import { cn, plural } from "@/lib/utils"
import { contentOf, contentUrl, previewUrl, thumbUrl } from "./api"
import { KindIcon } from "./kind-icon"

const endsIn = (f: FileEntity, endings: string[]) => endings.includes(f.title.split(".").at(-1)?.toLowerCase() ?? "")

const isTable = (f: FileEntity) =>
  endsIn(f, ["csv", "tsv", "tab"]) || ["text/csv", "text/tab-separated-values"].includes(f.metadata.mime ?? "")

const isProse = (f: FileEntity) => endsIn(f, ["txt", "md", "markdown", "text"]) || f.metadata.kind === "document"

export function Viewer({ file: f }: { file: FileEntity }) {
  if (isTable(f)) return <Table file={f} />
  switch (f.metadata.kind) {
    case "image":
      return <Picture file={f} />
    case "pdf":
      return <Pdf file={f} />
    case "video":
      return (
        <video
          src={contentUrl(f)}
          poster={f.metadata.thumb ? thumbUrl(f) : undefined}
          controls
          playsInline
          preload="metadata"
          className="max-h-[calc(100dvh-13rem)] w-full rounded-xl bg-black"
        />
      )
    case "audio":
      return <Sound file={f} />
    case "text":
    case "document":
      return <Words file={f} />
    default:
      return <Unknown file={f} />
  }
}

const asKept = ["image/heic", "image/heif", "image/tiff"]

function Picture({ file: f }: { file: FileEntity }) {
  const { width = 0, height = 0, mime = "", thumb } = f.metadata
  const [large, setLarge] = useState(false)
  const drawable = !asKept.includes(mime)
  if (!drawable && !thumb) return <Unknown file={f} />
  const tall = width > 0 && height > 2.5 * width
  if (tall)
    return (
      <div className="h-[calc(100dvh-13rem)] overflow-y-auto rounded-xl bg-muted">
        <img src={drawable ? contentUrl(f) : previewUrl(f)} alt="" className="mx-auto w-full max-w-3xl" />
      </div>
    )
  return (
    <div className={cn("rounded-xl bg-muted", large && "max-h-[calc(100dvh-13rem)] overflow-auto")}>
      <button
        onClick={() => setLarge(!large)}
        aria-label={large ? "Fit it on the page" : "Show it in full size"}
        title={large ? "Fit it on the page" : "Show it in full size"}
        className={cn("block", large ? "cursor-zoom-out" : "w-full cursor-zoom-in")}
      >
        <img
          src={large && drawable ? contentUrl(f) : previewUrl(f)}
          alt=""
          width={width || undefined}
          height={height || undefined}
          className={large ? "h-auto max-w-none" : "mx-auto h-auto max-h-[calc(100dvh-13rem)] w-auto max-w-full object-contain"}
        />
      </button>
    </div>
  )
}

export const opensPdf = !navigator.pdfViewerEnabled

function Pdf({ file: f }: { file: FileEntity }) {
  if (!opensPdf)
    return <iframe src={contentUrl(f)} title={f.title} className="min-h-[calc(100dvh-13rem)] w-full flex-1 rounded-xl border bg-muted" />
  return (
    <a href={contentUrl(f)} target="_blank" rel="noreferrer" className="block">
      {f.metadata.thumb && <img src={thumbUrl(f)} alt="" className="mx-auto w-full max-w-md rounded-xl border bg-card" />}
      <span className="mx-auto mt-4 flex h-11 w-full max-w-md items-center justify-center gap-2 rounded-md bg-primary text-[15px] font-medium text-primary-foreground">
        <ExternalLink className="size-4" /> Open the PDF
      </span>
    </a>
  )
}

function Sound({ file: f }: { file: FileEntity }) {
  const { tags = {}, thumb } = f.metadata
  const facts = [tags.artist || tags.album_artist, tags.album, (tags.date || tags.year || "").slice(0, 4), tags.genre].filter(Boolean)
  return (
    <div className="flex max-w-3xl items-center gap-6 max-sm:flex-col max-sm:items-stretch">
      {thumb ? (
        <img src={thumbUrl(f)} alt="" className="size-48 shrink-0 rounded-xl object-cover shadow-sm max-sm:mx-auto" />
      ) : (
        <div className="flex size-48 shrink-0 items-center justify-center rounded-xl bg-verdigris/12 text-verdigris max-sm:mx-auto">
          <KindIcon kind="audio" className="size-12" />
        </div>
      )}
      <div className="min-w-0 flex-1">
        <p className="font-serif text-[24px] leading-8 font-medium max-sm:text-center">{tags.title || f.title}</p>
        {facts.length > 0 && <p className="mt-0.5 text-[15px] text-muted-foreground max-sm:text-center">{facts.join(" · ")}</p>}
        <audio src={contentUrl(f)} controls className="mt-5 w-full" />
      </div>
    </div>
  )
}

const rowsAtOnce = 200

const isNumber = (cell: string) => /^\s*[-+(]?[€$£¥]?\s?[\d.,\s]*\d\s?%?\)?\s*([A-Z]{3}|[€$£¥])?\s*$/.test(cell)

function numericColumns(rows: string[][], across: number) {
  return Array.from({ length: across }, (_, i) => {
    const filled = rows.map((r) => r[i] ?? "").filter((c) => c.trim())
    return filled.length > 0 && filled.every(isNumber)
  })
}

function Table({ file: f }: { file: FileEntity }) {
  const { data, error, isFetching, hasNextPage, fetchNextPage } = useInfiniteQuery({
    queryKey: [...keys.files, "table", f.id, contentOf(f)],
    initialPageParam: 1,
    queryFn: ({ pageParam: from }) =>
      unwrap(api.GET("/api/v1/files/{id}/table", { params: { path: { id: f.id }, query: { rows: `${from}-${from + rowsAtOnce - 1}` } } })),
    getNextPageParam: (last) => last.next_row,
    retry: false,
    throwOnError: false,
  })
  if (error) return <Words file={f} />
  if (!data) return null
  const { columns, total_rows: total } = data.pages[0]
  const rows = data.pages.flatMap((p) => p.rows)
  const across = Math.max(columns?.length ?? 0, ...rows.map((r) => r.length))
  const numeric = numericColumns(rows.slice(0, rowsAtOnce), across)
  const cell = "border-b px-3 py-2 text-left align-top first:pl-4 last:pr-4"
  return (
    <>
      <div className="max-h-[calc(100dvh-13rem)] w-fit max-w-full overflow-auto rounded-xl border bg-card">
        <table className="border-separate border-spacing-0 text-[14px] leading-5">
          {columns && (
            <thead>
              <tr>
                {Array.from({ length: across }, (_, i) => (
                  <th
                    key={i}
                    scope="col"
                    className={cn(cell, "sticky top-0 bg-card text-[13px] font-medium whitespace-nowrap", numeric[i] && "text-right")}
                  >
                    {columns[i]}
                  </th>
                ))}
              </tr>
            </thead>
          )}
          <tbody className="[&>tr:last-child>td]:border-b-0">
            {rows.map((row, n) => (
              <tr key={n} className="hover:bg-accent/40">
                {Array.from({ length: across }, (_, i) => (
                  <td key={i} className={cn(cell, numeric[i] ? "text-right whitespace-nowrap tabular-nums" : "max-w-96 min-w-24")}>
                    {row[i]}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
        {hasNextPage && <More waits={isFetching} load={() => void fetchNextPage()} />}
      </div>
      <p className="mt-2 text-[13px] text-muted-foreground tabular-nums">
        {plural(total, "row")}, {plural(across, "column")}
      </p>
    </>
  )
}

function Words({ file: f }: { file: FileEntity }) {
  const { data, error, isFetching, hasNextPage, fetchNextPage } = useInfiniteQuery({
    queryKey: [...keys.files, "words", f.id, contentOf(f), f.metadata.indexed],
    initialPageParam: 0,
    queryFn: ({ pageParam: offset }) => unwrap(api.GET("/api/v1/files/{id}/text", { params: { path: { id: f.id }, query: { offset } } })),
    getNextPageParam: (last) => last.next_offset,
    retry: false,
    throwOnError: false,
  })
  const text = data?.pages.map((p) => p.text).join("") ?? ""
  if (!text.trim()) return data || error ? <Unknown file={f} /> : null
  return (
    <div>
      <pre
        className={cn(
          "whitespace-pre-wrap [overflow-wrap:anywhere]",
          isProse(f)
            ? "max-w-[44rem] font-sans text-[15px] leading-6.5"
            : "rounded-xl border bg-card p-4 font-mono text-[13px] leading-5.5",
        )}
      >
        {text}
      </pre>
      {hasNextPage && <More waits={isFetching} load={() => void fetchNextPage()} />}
      {f.metadata.kind === "document" && (
        <p className="mt-6 text-[13px] text-muted-foreground">These are the words in it. Download it to see it as it was made.</p>
      )}
    </div>
  )
}

function Unknown({ file: f }: { file: FileEntity }) {
  const { kind = "other", thumb } = f.metadata
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-4 rounded-xl border border-dashed px-6 py-16 text-center">
      {thumb ? (
        <img src={thumbUrl(f)} alt="" className="max-h-80 rounded-xl border" />
      ) : (
        <KindIcon kind={kind} className="size-10 text-muted-foreground" />
      )}
      <p className="text-[15px] text-muted-foreground">Arza can't show this one. Download it to open it with an app that can.</p>
      <Button variant="outline" asChild>
        <a href={contentUrl(f)} download={f.title}>
          Download
        </a>
      </Button>
    </div>
  )
}
