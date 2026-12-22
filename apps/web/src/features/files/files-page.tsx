import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useSearch } from "@tanstack/react-router"
import { format } from "date-fns"
import {
  FileAudio,
  FileText,
  FileVideo,
  File as FileIcon,
  FolderPlus,
  FolderUp,
  Image as ImageIcon,
  Loader2,
  Lock,
  Search,
  Upload,
} from "lucide-react"
import { useEffect, useMemo, useRef, useState, type ChangeEvent } from "react"
import { api, unwrap } from "@/api/client"
import { isOneOf, type EntityOf } from "@/api/items"
import { keys } from "@/api/keys"
import type { FileFolderEntity, FileKind } from "@/api/schema"
import { FilterChips, PageHeader, PageTools } from "@/components/page"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Tiles } from "@/components/virtual"
import { clock } from "@/lib/clock"
import { usePaged, type Page } from "@/lib/paged"
import { usePicture } from "@/lib/picture"
import { plural } from "@/lib/utils"
import { canPickFolders, kindLabel, pickedFromDrop, pickedFromInput, readText, thumbUrl } from "./api"
import { Breadcrumb, FileTileMenu, FolderTile, folderPath, useFileFolders, useFolderActions, useFoldersIn } from "./folders"
import { useUpload } from "./uploads"

const filters: { id: FileKind | ""; label: string }[] = [
  { id: "", label: "All" },
  { id: "image", label: "Photos" },
  { id: "pdf", label: "PDFs" },
  { id: "document", label: "Documents" },
  { id: "text", label: "Text" },
  { id: "video", label: "Videos" },
  { id: "audio", label: "Audio" },
  { id: "other", label: "Other" },
]

const mostFound = 100
const pause = 200

type FileItem = EntityOf<"file">
type View = { folder?: string; kind: FileKind | ""; words: string }

async function loadFiles({ folder, kind, words }: View, limit: number, offset: number): Promise<Page<FileItem>> {
  const only = kind || undefined
  if (words) {
    const found = await unwrap(api.GET("/api/v1/search", { params: { query: { q: words, type: ["file"], kind: only, limit: mostFound } } }))
    const rows = found.filter((f) => isOneOf(f, ["file"]))
    return { rows, total: rows.length }
  }
  const place = kind ? { kind } : folder ? { folder_id: folder } : { top: true }
  const { files, total } = await unwrap(api.GET("/api/v1/files", { params: { query: { ...place, limit, offset } } }))
  return { rows: files, total }
}

export function FilesPage() {
  const [kind, setKind] = useState<FileKind | "">("")
  const [q, setQ] = useState("")
  const [words, setWords] = useState("")
  const [dragging, setDragging] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const folderInput = useRef<HTMLInputElement>(null)
  const { folder } = useSearch({ from: "/app/files" })
  const navigate = useNavigate()
  const upload = useUpload(folder)
  const { data: folders = [], isSuccess: foldersLoaded } = useFileFolders()
  const { move, newFolder } = useFolderActions()
  const path = folderPath(folders, folder)
  const current = path.at(-1)
  const gone = Boolean(folder && foldersLoaded && !current)
  useEffect(() => {
    if (gone) void navigate({ to: "/files", replace: true })
  }, [gone, navigate])
  useEffect(() => {
    const t = setTimeout(() => setWords(q.trim()), q ? pause : 0)
    return () => clearTimeout(t)
  }, [q])

  const pick = (e: ChangeEvent<HTMLInputElement>) => {
    if (e.target.files) upload(pickedFromInput(e.target.files))
    e.target.value = ""
  }
  const uploadLabel = (
    <>
      <Upload className="size-3.5" />
      Upload
    </>
  )

  return (
    <div
      className="relative h-full"
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes("Files")) {
          e.preventDefault()
          setDragging(true)
        }
      }}
      onDragLeave={(e) => {
        if (!(e.relatedTarget instanceof Node) || !e.currentTarget.contains(e.relatedTarget)) setDragging(false)
      }}
      onDrop={(e) => {
        e.preventDefault()
        setDragging(false)
        if (e.dataTransfer.types.includes("Files")) upload(pickedFromDrop(e.dataTransfer))
      }}
    >
      <div className="h-full overflow-y-auto">
        <div className="w-full px-10 pt-5 pb-16 max-md:px-4 max-md:pt-2 max-md:pb-10">
          <PageHeader
            plain
            repeats={path.length === 0}
            title={
              <>
                <Breadcrumb path={path} onMove={move} />
                {current?.locked && (
                  <span
                    title="Hidden from AI"
                    className="flex items-center gap-1 self-center font-sans text-xs font-normal tracking-normal text-muted-foreground"
                  >
                    <Lock className="size-3.5" /> Hidden from AI
                  </span>
                )}
              </>
            }
            actions={
              <>
                <Button
                  variant="outline"
                  size="sm"
                  className="h-8"
                  onClick={() => void newFolder(folder)}
                  title="New folder"
                  aria-label="New folder"
                >
                  <FolderPlus className="size-3.5" />
                  <span className="max-md:hidden">New folder</span>
                </Button>
                {canPickFolders ? (
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button size="sm" className="h-8">
                        {uploadLabel}
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem onSelect={() => input.current?.click()}>
                        <FileIcon className="size-3.5" />
                        Files
                      </DropdownMenuItem>
                      <DropdownMenuItem onSelect={() => folderInput.current?.click()}>
                        <FolderUp className="size-3.5" />
                        Folder
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                ) : (
                  <Button size="sm" className="h-8" onClick={() => input.current?.click()}>
                    {uploadLabel}
                  </Button>
                )}
                <input ref={input} type="file" multiple hidden onChange={pick} />
                <input ref={folderInput} type="file" multiple hidden onChange={pick} {...{ webkitdirectory: "" }} />
              </>
            }
          />
          <PageTools
            className="mb-0"
            right={
              <div className="relative w-64 max-md:w-full">
                <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
                <Input
                  value={q}
                  onChange={(e) => setQ(e.target.value)}
                  aria-label="Search files"
                  placeholder="Search names and text inside…"
                  className="h-8 pl-8"
                />
              </div>
            }
          >
            <FilterChips value={kind} onChange={setKind} options={filters} />
          </PageTools>
          <Contents
            key={`${kind} ${words} ${folder}`}
            view={{ folder, kind, words }}
            folders={folders}
            onUpload={() => input.current?.click()}
          />
        </div>
      </div>
      {dragging && (
        <div className="pointer-events-none absolute inset-3 flex items-center justify-center rounded-2xl border-2 border-dashed border-foreground/40 bg-background/80 text-sm font-medium">
          Drop to upload
        </div>
      )}
    </div>
  )
}

const across = (width: number) => (width < 560 ? 2 : width < 620 ? 3 : width < 700 ? 4 : 5)
const captions = 44

function Contents({ view, folders, onUpload }: { view: View; folders: FileFolderEntity[]; onUpload: () => void }) {
  const { folder, kind, words } = view
  const browsing = !words && !kind
  const { total, at, show } = usePaged([...keys.files, "list", kind, words, browsing ? (folder ?? "top") : "all"], (limit, offset) =>
    loadFiles(view, limit, offset),
  )
  const { data: inside } = useFoldersIn(folder, browsing)
  const here = useMemo(
    () =>
      browsing
        ? folders
            .filter((f) => (f.parent_id ?? undefined) === folder)
            .sort((a, b) => a.title.localeCompare(b.title, undefined, { numeric: true }))
        : [],
    [browsing, folders, folder],
  )
  const count = here.length + (total ?? 0)
  const sections = useMemo(() => [{ key: "all", count }], [count])

  if (total === undefined) return null
  if (count === 0)
    return (
      <button
        onClick={onUpload}
        className="mt-10 flex w-full flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed py-20 text-sm text-muted-foreground hover:bg-accent/30"
      >
        <Upload className="size-6" />
        {browsing ? "Drop photos, PDFs and documents here, or click to upload." : "Nothing matches."}
        {browsing && (
          <span className="max-w-md text-xs">Arza reads the text in documents and images so you can search for what's inside them.</span>
        )}
      </button>
    )
  return (
    <>
      {total > 0 && (
        <p role="status" className="mt-5 text-xs text-muted-foreground tabular-nums">
          {words && total === mostFound ? `The ${mostFound} best matches` : plural(total, "file")}
        </p>
      )}
      <Tiles
        className="mt-3"
        sections={sections}
        across={across}
        gap={16}
        height={(width) => width + captions}
        keyOf={(i) => here[i]?.id ?? at(i - here.length)?.id ?? i}
        onRange={(from, to) => show(from - here.length, to - here.length)}
      >
        {(i) => {
          if (i < here.length) return <FolderTile folder={here[i]} all={folders} inside={inside?.get(here[i].id)} />
          const f = at(i - here.length)
          if (!f) return <div className="aspect-square rounded-xl border bg-muted" />
          return (
            <FileTileMenu file={f} all={folders}>
              <FileTile f={f} />
            </FileTileMenu>
          )
        }}
      </Tiles>
    </>
  )
}

export function KindIcon({ kind, className }: { kind?: FileKind; className?: string }) {
  const Icon =
    kind === "image"
      ? ImageIcon
      : kind === "video"
        ? FileVideo
        : kind === "audio"
          ? FileAudio
          : kind === "pdf" || kind === "document" || kind === "text"
            ? FileText
            : FileIcon
  return <Icon className={className} />
}

const kindColor: Record<FileKind, string> = {
  image: "var(--chart-5)",
  pdf: "var(--chart-4)",
  document: "var(--chart-1)",
  video: "var(--chart-3)",
  audio: "var(--chart-2)",
  text: "var(--muted-foreground)",
  other: "var(--muted-foreground)",
}

function FileTile({ f }: { f: FileItem }) {
  const { kind = "other", thumb, indexed, taken_at: taken, duration } = f.metadata
  const { data: textStart } = useQuery({
    queryKey: [...keys.files, "text-start", f.id],
    enabled: kind === "text" && !thumb,
    staleTime: Infinity,
    queryFn: async () => (await readText(f.id, 1600)).slice(0, 400),
  })
  const picture = usePicture(thumb ? thumbUrl(f) : undefined)
  return (
    <Link to="/files/$id" params={{ id: f.id }} draggable={false} className="group block">
      <div className="relative aspect-square overflow-hidden rounded-xl border bg-muted">
        {picture.src ? (
          <img
            {...picture}
            alt=""
            loading="lazy"
            className="absolute inset-0 size-full object-cover transition-transform group-hover:scale-[1.02]"
          />
        ) : textStart ? (
          <div className="absolute inset-0 overflow-hidden bg-background p-3 text-[10px] leading-snug whitespace-pre-wrap text-muted-foreground [mask-image:linear-gradient(to_bottom,black_70%,transparent)]">
            {textStart}
          </div>
        ) : (
          <div
            className="absolute inset-0 flex flex-col items-center justify-center gap-2 p-3 text-center"
            style={{ backgroundColor: `color-mix(in oklab, ${kindColor[kind]} 12%, var(--muted))`, color: kindColor[kind] }}
          >
            <KindIcon kind={kind} className="size-9 opacity-70" />
            <span className="text-[11px] font-medium tracking-wide uppercase opacity-80">
              {f.title.includes(".") ? f.title.split(".").pop()?.slice(0, 5) : kindLabel[kind]}
            </span>
          </div>
        )}
        {!indexed && (
          <div className="absolute top-2 left-2 rounded-full bg-background/90 p-1" title="Reading the file…">
            <Loader2 className="size-3.5 animate-spin" />
          </div>
        )}
        {duration ? (
          <span className="absolute right-2 bottom-2 rounded-[3px] bg-black/70 px-1.5 py-0.5 text-[10px] text-white tabular-nums">
            {clock(duration)}
          </span>
        ) : null}
      </div>
      <div className="mt-1.5 truncate text-sm group-hover:underline">{f.title}</div>
      <div className="text-xs text-muted-foreground">{format(new Date(taken ?? f.created_at), "d MMM yyyy")}</div>
    </Link>
  )
}
