import { useQuery, useQueryClient } from "@tanstack/react-query"
import { useNavigate, useParams } from "@tanstack/react-router"
import { format } from "date-fns"
import { Download, ExternalLink, Loader2, Trash2 } from "lucide-react"
import { useEffect, useState } from "react"
import { toast } from "sonner"
import { keys, useDeleteEntity, useEntity, useUpdateEntity } from "@/api/hooks"
import { BackLink, BarButton, barButton, Page, TopBar } from "@/components/page"
import { EntityLinksSection } from "@/components/entity-links"
import { useFileFolders } from "./folders"
import { Button } from "@/components/ui/button"
import { contentUrl, fileMeta, filesKey, fileUrl, formatDuration, formatSize, kindLabel, readText, thumbUrl } from "./api"
import { KindIcon } from "./files-page"
import { useDocumentTitle } from "@/lib/document-title"

const textPeek = 1 << 16

export function FilePage() {
  const { id } = useParams({ from: "/app/files/$id" })
  const { data: f, isLoading } = useEntity(id)
  useDocumentTitle(f?.title)
  const { data: folders = [] } = useFileFolders()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const update = useUpdateEntity()
  const remove = useDeleteEntity()
  const [title, setTitle] = useState("")
  useEffect(() => {
    if (f) setTitle(f.title)
  }, [f])
  const { data: text } = useQuery({
    queryKey: [...filesKey, "text", id],
    enabled: f?.metadata?.kind === "text",
    queryFn: () => readText(id, textPeek),
  })
  const reading = f?.type === "file" && !f.metadata?.indexed
  useEffect(() => {
    if (!reading) return
    const t = setInterval(() => qc.invalidateQueries({ queryKey: keys.entity(id) }), 2000)
    return () => clearInterval(t)
  }, [reading, id, qc])

  if (isLoading) return null
  if (!f || f.type !== "file") {
    return <div className="p-10 text-sm text-muted-foreground">This file no longer exists.</div>
  }
  const kind = fileMeta<string>(f, "kind") ?? "other"
  const mime = fileMeta<string>(f, "mime") ?? ""
  const status = fileMeta(f, "indexed") ? undefined : "processing"
  const taken = fileMeta<string>(f, "taken_at")
  // A file with nothing to look at but its text (a text file, a document without a picture) shows the text itself.
  const textOnly = Boolean(text) && !["image", "pdf", "video", "audio"].includes(kind) && !fileMeta(f, "thumb")
  const facts = [
    kindLabel[kind],
    formatSize(fileMeta<number>(f, "size")),
    kind !== "audio" && fileMeta<number>(f, "width") ? `${fileMeta<number>(f, "width")} × ${fileMeta<number>(f, "height")}` : "",
    fileMeta<number>(f, "pages") ? `${fileMeta<number>(f, "pages")} pages` : "",
    formatDuration(fileMeta<number>(f, "duration")),
  ].filter(Boolean)

  const saveTitle = () => {
    const t = title.trim()
    if (t && t !== f.title) update.mutate({ id, title: t }, { onSuccess: () => qc.invalidateQueries({ queryKey: filesKey }) })
    else setTitle(f.title)
  }

  const folderName = f.parent_id ? folders.find((x) => x.id === f.parent_id)?.title : undefined
  const bar = (
    <TopBar back={<BackLink to="/files" search={f.parent_id ? { folder: f.parent_id } : undefined} label={folderName ?? "Files"} />}>
      <a href={fileUrl(f.id, "content", true)} className={barButton} title="Download">
        <Download /> <span className="max-md:hidden">Download</span>
      </a>
      <a href={fileUrl(f.id)} target="_blank" rel="noreferrer" className={barButton} title="Open in a new tab">
        <ExternalLink /> <span className="max-md:hidden">Open</span>
      </a>
      <BarButton
        icon={<Trash2 />}
        label="Delete"
        showLabel={false}
        className="hover:text-destructive"
        onClick={() =>
          remove.mutate(f, {
            onSuccess: () => {
              toast.success("Deleted")
              qc.invalidateQueries({ queryKey: filesKey })
              navigate({ to: "/files" })
            },
          })
        }
      />
    </TopBar>
  )

  return (
    <Page bar={bar} className="pt-2">
      <input
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        onBlur={saveTitle}
        onKeyDown={(e) => e.key === "Enter" && (e.currentTarget as HTMLInputElement).blur()}
        className="w-full bg-transparent font-serif text-[32px] leading-tight font-medium tracking-tight outline-none"
      />
      <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
        <span>{facts.join(" · ")}</span>
        {taken && <span>Taken {format(new Date(taken), "d MMM yyyy, HH:mm")}</span>}
        <span>Uploaded {format(new Date(f.created_at), "d MMM yyyy")}</span>
      </div>
      {status === "processing" && (
        <p className="mt-3 flex items-center gap-2 text-sm text-muted-foreground">
          <Loader2 className="size-3.5 animate-spin" /> Reading the file…
        </p>
      )}

      <div className="mt-6">
        {textOnly ? (
          <ExtractedText id={f.id} text={text} truncated={(fileMeta<number>(f, "size") ?? 0) > textPeek} />
        ) : kind === "audio" ? (
          <Song
            id={f.id}
            version={f.version}
            tags={fileMeta<Record<string, string>>(f, "tags") ?? {}}
            hasCover={Boolean(fileMeta(f, "thumb"))}
          />
        ) : (
          <Preview
            version={f.version}
            id={f.id}
            kind={kind}
            mime={mime}
            hasThumb={Boolean(fileMeta(f, "thumb"))}
            tall={(fileMeta<number>(f, "height") ?? 0) > 2.5 * (fileMeta<number>(f, "width") ?? Infinity)}
          />
        )}
      </div>

      <EntityLinksSection entityId={f.id} className="mt-10" />
    </Page>
  )
}

function Preview({
  id,
  version,
  kind,
  mime,
  hasThumb,
  tall,
}: {
  id: string
  version: number
  kind: string
  mime: string
  hasThumb: boolean
  tall: boolean
}) {
  const src = contentUrl({ id, version })
  if (kind === "image" && tall && mime !== "image/heic" && mime !== "image/heif") {
    return (
      <div className="max-h-[75vh] overflow-y-auto rounded-xl border bg-muted">
        <img src={src} alt="" className="w-full" />
      </div>
    )
  }
  if (kind === "image" && mime !== "image/heic" && mime !== "image/heif") {
    return <img src={src} alt="" className="max-h-[75vh] w-full rounded-xl border bg-muted object-contain" />
  }
  if (kind === "image" && hasThumb) {
    return <img src={thumbUrl({ id, version })} alt="" className="max-h-[75vh] w-full rounded-xl border bg-muted object-contain" />
  }
  if (kind === "pdf") {
    return <iframe src={src} title="PDF" className="h-[80vh] w-full rounded-xl border bg-muted" />
  }
  if (kind === "video") {
    return <video src={src} controls preload="metadata" className="max-h-[75vh] w-full rounded-xl border bg-black" />
  }
  if (kind === "audio") {
    return <audio src={src} controls className="w-full" />
  }
  if (hasThumb) {
    return <img src={thumbUrl({ id, version })} alt="" className="max-h-[60vh] rounded-xl border" />
  }
  return (
    <div className="flex h-40 items-center justify-center rounded-xl border bg-muted text-muted-foreground">
      <KindIcon kind={kind} className="size-10 opacity-50" />
    </div>
  )
}

/** A song: its cover and what its tags say, above the player. */
function Song({ id, version, tags, hasCover }: { id: string; version: number; tags: Record<string, string>; hasCover: boolean }) {
  const rows = [
    ["Artist", tags.artist || tags.album_artist],
    ["Album", tags.album],
    ["Year", (tags.date || tags.year || "").slice(0, 4)],
    ["Genre", tags.genre],
    ["Track", tags.track],
  ].filter(([, v]) => v)
  return (
    <div className="rounded-xl border p-4">
      <div className="flex gap-5 max-sm:flex-col">
        {hasCover ? (
          <img src={thumbUrl({ id, version })} alt="" className="size-40 shrink-0 rounded-xl object-cover shadow-sm" />
        ) : (
          <div className="flex size-40 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            <KindIcon kind="audio" className="size-10 opacity-50" />
          </div>
        )}
        <div className="min-w-0 flex-1 self-center">
          {tags.title && <div className="truncate text-lg font-semibold">{tags.title}</div>}
          <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
            {rows.map(([k, v]) => (
              <div key={k} className="contents">
                <dt className="text-muted-foreground">{k}</dt>
                <dd className="truncate">{v}</dd>
              </div>
            ))}
          </dl>
        </div>
      </div>
      <audio src={contentUrl({ id, version })} controls className="mt-4 w-full" />
    </div>
  )
}

function ExtractedText({ id, text, truncated }: { id: string; text?: string; truncated: boolean }) {
  const [full, setFull] = useState<string | null>(null)
  if (!text) return null
  const shown = full ?? text
  const loadAll = async () => setFull(await readText(id))
  return (
    <div>
      <pre className="max-h-[75vh] overflow-auto rounded-xl border bg-card p-5 font-sans text-sm leading-relaxed whitespace-pre-wrap">
        {shown}
      </pre>
      {truncated && full === null && (
        <Button variant="ghost" size="sm" className="mt-2" onClick={loadAll}>
          Show all
        </Button>
      )}
    </div>
  )
}
