import { useNavigate, useParams } from "@tanstack/react-router"
import { Download, ExternalLink, Loader2, MoreHorizontal } from "lucide-react"
import { ApiError } from "@/api/client"
import { useEntity } from "@/api/hooks"
import type { FileEntity } from "@/api/schema"
import { EntityLinks } from "@/components/entity-links"
import { BackLink, barButton, Page, TopBar } from "@/components/page"
import { useBelongsTo } from "@/components/places"
import { Missing } from "@/components/route-error"
import { TitleField } from "@/components/saving"
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { dropdownParts } from "@/components/ui/menu-parts"
import { clock } from "@/lib/clock"
import { fullDay, momentInWords } from "@/lib/dates"
import { useOwnersZone } from "@/lib/settings"
import { wallTime } from "@/lib/zone"
import { useDocumentTitle } from "@/lib/document-title"
import { plural } from "@/lib/utils"
import { contentUrl, downloadUrl, formatSize, kindOf } from "./api"
import { FileMenu, useFileFolders } from "./folders"
import { opensPdf, Viewer } from "./viewers"

export function FilePage() {
  const { id } = useParams({ from: "/app/files/$id" })
  const { data: item, error } = useEntity(id)
  useBelongsTo("/files")
  useDocumentTitle(item?.title)
  const bar = <TopBar back={<BackLink to="/files" label="Files" />} />
  if ((error instanceof ApiError && error.status === 404) || (item && item.type !== "file"))
    return (
      <Page bar={bar}>
        <Missing what="file" to="/files" place="Files" />
      </Page>
    )
  if (!item) return <Page bar={bar}>{null}</Page>
  return <Shown key={item.id} file={item} />
}

function Shown({ file: f }: { file: FileEntity }) {
  const { data: folders = [] } = useFileFolders()
  const zone = useOwnersZone()
  const navigate = useNavigate()
  const inFolder = f.parent_id ? { folder: f.parent_id } : {}
  const { kind, size, width = 0, height = 0, pages, duration, taken_at: taken, indexed } = f.metadata
  const facts = [
    kindOf(f),
    formatSize(size),
    kind !== "audio" && width ? `${width} × ${height}` : "",
    pages && plural(pages, "page"),
    duration && clock(duration),
    taken ? `taken ${momentInWords(wallTime(zone, taken))}` : `added ${fullDay(f.created_at)}`,
  ].filter(Boolean)

  return (
    <Page
      className="flex min-h-full flex-col pt-3"
      bar={
        <TopBar back={<BackLink to="/files" search={inFolder} label={folders.find((x) => x.id === f.parent_id)?.title ?? "Files"} />}>
          <a href={downloadUrl(f.id)} className={barButton} title="Download" aria-label="Download">
            <Download /> <span className="max-md:hidden">Download</span>
          </a>
          {!(kind === "pdf" && opensPdf) && (
            <a
              href={contentUrl({ id: f.id })}
              target="_blank"
              rel="noreferrer"
              className={barButton}
              title="Open in a new tab"
              aria-label="Open in a new tab"
            >
              <ExternalLink /> <span className="max-md:hidden">Open</span>
            </a>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button className={barButton} title="More" aria-label="More">
                <MoreHorizontal />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <FileMenu parts={dropdownParts} file={f} all={folders} gone={() => void navigate({ to: "/files", search: inFolder })} />
            </DropdownMenuContent>
          </DropdownMenu>
        </TopBar>
      }
    >
      <div>
        <TitleField
          item={f}
          required
          className="block font-serif text-[32px] leading-[1.25] font-medium tracking-tight max-md:text-[24px]"
        />
      </div>
      <p className="mt-0.5 text-[13px] text-muted-foreground tabular-nums">{facts.join(" · ")}</p>
      {!indexed && (
        <p role="status" className="mt-2 flex items-center gap-2 text-[13px] text-muted-foreground">
          <Loader2 className="size-3.5 animate-spin" /> Arza is reading it, so you can find it by what it says.
        </p>
      )}
      <div className="mt-5 flex flex-col has-[iframe]:flex-1">
        <Viewer file={f} />
      </div>
      <EntityLinks entityId={f.id} className="mt-6" />
    </Page>
  )
}
