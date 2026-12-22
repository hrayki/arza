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
import { useEffect, useRef, useState, type ChangeEvent } from "react"
import { api, unwrap } from "@/api/client"
import { searchEntities } from "@/api/hooks"
import { FilterChips, PageHeader, PageTools } from "@/components/page"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import {
  asFileItem,
  canPickFolders,
  fileMeta,
  filesKey,
  thumbUrl,
  formatDuration,
  kindLabel,
  pickedFromDrop,
  pickedFromInput,
  readText,
  type FileItem,
} from "./api"
import { useUpload } from "./uploads"
import { Breadcrumb, FileTileMenu, FolderTile, folderPath, useFileFolders, useFolderActions, useFoldersIn } from "./folders"

const filters = [
  { id: "", label: "All" },
  { id: "image", label: "Photos" },
  { id: "pdf", label: "PDFs" },
  { id: "document", label: "Documents" },
  { id: "video", label: "Videos" },
  { id: "audio", label: "Audio" },
  { id: "other", label: "Other" },
]

const shown = 300

export function FilesPage() {
  const [kind, setKind] = useState("")
  const [q, setQ] = useState("")
  const [dragging, setDragging] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const folderInput = useRef<HTMLInputElement>(null)
  const { folder } = useSearch({ strict: false }) as { folder?: string }
  const navigate = useNavigate()
  const upload = useUpload(folder)
  const browsing = !q && !kind
  const { data: items = [], isLoading } = useQuery({
    queryKey: [...filesKey, kind, q, browsing ? (folder ?? "root") : "all"],
    queryFn: async () =>
      (q
        ? await searchEntities(q, ["file"], 100)
        : ((await unwrap(
            api.GET("/api/v1/entities", {
              params: {
                query: { type: "file", newest: true, limit: shown, ...(browsing ? { parent_id: folder, root_only: !folder } : { kind }) },
              },
            }),
          )) ?? [])
      )
        .map(asFileItem)
        .filter((f) => !kind || fileMeta(f, "kind") === kind)
        .sort((a, b) => b.created_at.localeCompare(a.created_at))
        .slice(0, shown),
    refetchInterval: (query) => (query.state.data?.some((f) => !fileMeta(f, "indexed")) ? 2000 : false),
  })
  const { data: folders = [], isSuccess: foldersLoaded } = useFileFolders()
  const { data: inside } = useFoldersIn(folder, browsing)
  const { move, newFolder } = useFolderActions()
  const path = folderPath(folders, folder)
  const here = folders
    .filter((f) => (f.parent_id ?? undefined) === folder)
    .sort((a, b) => a.title.localeCompare(b.title, undefined, { numeric: true }))
  const current = path.at(-1)
  const gone = Boolean(folder && foldersLoaded && !current)
  useEffect(() => {
    if (gone) navigate({ to: "/files", replace: true })
  }, [gone, navigate])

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
      className="relative h-full overflow-y-auto"
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes("Files")) {
          e.preventDefault()
          setDragging(true)
        }
      }}
      onDragLeave={(e) => {
        if (e.currentTarget === e.target) setDragging(false)
      }}
      onDrop={(e) => {
        e.preventDefault()
        setDragging(false)
        upload(pickedFromDrop(e.dataTransfer))
      }}
    >
      <div className="w-full px-10 pt-5 pb-16 max-md:px-4 max-md:pt-2 max-md:pb-10">
        <PageHeader
          plain
          repeats={path.length === 0}
          title={
            <>
              <Breadcrumb path={path} onMove={move} />
              {current?.locked && (
                <span
                  title="Hidden from Arza"
                  className="flex items-center gap-1 self-center font-sans text-xs font-normal tracking-normal text-muted-foreground"
                >
                  <Lock className="size-3.5" /> Hidden from Arza
                </span>
              )}
            </>
          }
          actions={
            <>
              <Button variant="outline" size="sm" className="h-8" onClick={() => newFolder(folder)} title="New folder">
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

        {!isLoading && items.length === 0 && !(browsing && here.length > 0) ? (
          <button
            onClick={() => input.current?.click()}
            className="mt-10 flex w-full flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed py-20 text-sm text-muted-foreground hover:bg-accent/30"
          >
            <Upload className="size-6" />
            {q || kind ? "Nothing matches." : "Drop photos, PDFs and documents here, or click to upload."}
            {!q && !kind && (
              <span className="max-w-md text-xs">
                Arza reads the text in documents and images so you can search for what's inside them.
              </span>
            )}
          </button>
        ) : (
          <div className="mt-6 grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
            {browsing && here.map((f) => <FolderTile key={f.id} folder={f} all={folders} inside={inside?.get(f.id)} />)}
            {items.map((f) => (
              <FileTileMenu key={f.id} file={{ ...f, parent_id: browsing ? (folder ?? null) : undefined }} all={folders}>
                <FileTile f={f} />
              </FileTileMenu>
            ))}
          </div>
        )}
      </div>
      {dragging && (
        <div className="pointer-events-none absolute inset-3 flex items-center justify-center rounded-2xl border-2 border-dashed border-foreground/40 bg-background/80 text-sm font-medium">
          Drop to upload
        </div>
      )}
    </div>
  )
}

export function KindIcon({ kind, className }: { kind?: string; className?: string }) {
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

// Each kind of file wears one colour where it has no picture of its own.
const kindColor = (kind?: string) =>
  ({ image: "var(--chart-5)", pdf: "var(--chart-4)", document: "var(--chart-1)", video: "var(--chart-3)", audio: "var(--chart-2)" })[
    kind ?? ""
  ] ?? "var(--muted-foreground)"

function FileTile({ f }: { f: FileItem }) {
  const kind = fileMeta<string>(f, "kind")
  const thumb = fileMeta<string>(f, "thumb")
  const status = fileMeta(f, "indexed") ? undefined : "processing"
  const taken = fileMeta<string>(f, "taken_at")
  const duration = fileMeta<number>(f, "duration")
  const { data: textStart } = useQuery({
    queryKey: [...filesKey, "text-start", f.id],
    enabled: kind === "text" && !thumb,
    staleTime: Infinity,
    queryFn: async () => (await readText(f.id, 1600)).slice(0, 400),
  })
  const [failed, setFailed] = useState(false)
  return (
    <Link to="/files/$id" params={{ id: f.id }} className="group block">
      <div className="relative aspect-square overflow-hidden rounded-xl border bg-muted">
        {thumb && !failed ? (
          <img
            src={thumbUrl(f)}
            alt=""
            loading="lazy"
            onError={() => setFailed(true)}
            className="absolute inset-0 size-full object-cover transition-transform group-hover:scale-[1.02]"
          />
        ) : textStart ? (
          <div className="absolute inset-0 overflow-hidden bg-background p-3 text-[10px] leading-snug whitespace-pre-wrap text-muted-foreground [mask-image:linear-gradient(to_bottom,black_70%,transparent)]">
            {textStart}
          </div>
        ) : (
          <div
            className="absolute inset-0 flex flex-col items-center justify-center gap-2 p-3 text-center"
            style={{ backgroundColor: `color-mix(in oklab, ${kindColor(kind)} 12%, var(--muted))`, color: kindColor(kind) }}
          >
            <KindIcon kind={kind} className="size-9 opacity-70" />
            <span className="text-[11px] font-medium tracking-wide uppercase opacity-80">
              {f.title.includes(".") ? f.title.split(".").pop()?.slice(0, 5) : kindLabel[kind ?? "other"]}
            </span>
          </div>
        )}
        {status === "processing" && (
          <div className="absolute top-2 right-2 rounded-full bg-background/90 p-1" title="Reading the file…">
            <Loader2 className="size-3.5 animate-spin" />
          </div>
        )}
        {duration ? (
          <span className="absolute right-2 bottom-2 rounded-[3px] bg-black/70 px-1.5 py-0.5 text-[10px] text-white tabular-nums">
            {formatDuration(duration)}
          </span>
        ) : null}
      </div>
      <div className="mt-1.5 truncate text-sm group-hover:underline">{f.title}</div>
      <div className="text-xs text-muted-foreground">{format(new Date(taken ?? f.created_at), "d MMM yyyy")}</div>
    </Link>
  )
}
