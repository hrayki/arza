import type { PageAct } from "@/components/page-acts"
import { useNavigate, useSearch } from "@tanstack/react-router"
import { FolderPlus, FolderUp, LayoutGrid, List, MoreHorizontal, Search, Upload, X } from "lucide-react"
import { useEffect, useState } from "react"
import { api, unwrap } from "@/api/client"
import { isOneOf } from "@/api/items"
import { keys } from "@/api/keys"
import type { FileEntity, FileFolderEntity, FileKind, FileSort } from "@/api/schema"
import { folderGrid } from "@/components/folder-links"
import { Crumbs, FilterChips, Page, PageHeader, PageTools, SortBy } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { dropdownParts } from "@/components/ui/menu-parts"
import { SegmentedControl } from "@/components/ui/select"
import { fitting, Rows, Tiles } from "@/components/virtual"
import { useKeptScroll } from "@/lib/kept-scroll"
import { usePaged, type Page as Loaded } from "@/lib/paged"
import { pickFiles } from "@/lib/pick-files"
import { useSettled } from "@/lib/settled"
import { oneOf, stored } from "@/lib/stored"
import { useTyped } from "@/lib/typed"
import { useIsMobile } from "@/lib/use-mobile"
import { plural } from "@/lib/utils"
import { canPickFolders, pickedFromDrop, pickedFromInput } from "./api"
import { FileRow, FileTile } from "./file-face"
import { dropTarget, FolderCell, FolderMenu, folderPath, useFileFolders, useFolderActions, useFoldersIn } from "./folders"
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

const looks = ["list", "grid"] as const
const look = stored("arza.files.look", oneOf(looks, "list"))

const sorts = ["newest", "name", "largest"] as const satisfies FileSort[]
const order = stored("arza.files.sort", oneOf(sorts, "newest"))
const sortNames: Record<FileSort, string> = { newest: "Newest first", name: "Name", largest: "Largest first" }

const mostFound = 100

type Asked = { folder?: string; kind: FileKind | ""; words: string; sort: FileSort }

async function loadFiles({ folder, kind, words, sort }: Asked, limit: number, offset: number): Promise<Loaded<FileEntity>> {
  const only = kind || undefined
  if (words) {
    const found = await unwrap(api.GET("/api/v1/search", { params: { query: { q: words, type: ["file"], kind: only, limit: mostFound } } }))
    const rows = found.filter((f) => isOneOf(f, ["file"]))
    return { rows, total: rows.length }
  }
  const place = kind ? { kind } : folder ? { folder_id: folder } : { top: true }
  const { files, total } = await unwrap(api.GET("/api/v1/files", { params: { query: { ...place, sort, limit, offset } } }))
  return { rows: files, total }
}

export function FilesPage() {
  const { folder, find = "" } = useSearch({ from: "/app/files" })
  const navigate = useNavigate()
  const scroller = useKeptScroll()
  const [kind, setKind] = useState<FileKind | "">("")
  const [dragging, setDragging] = useState(false)
  const [over, setOver] = useState<string>()
  const upload = useUpload(folder)
  const { data: folders = [], isSuccess: foldersLoaded } = useFileFolders()
  const { move, newFolder } = useFolderActions()
  const path = folderPath(folders, folder)
  const here = path.at(-1)
  const sort = order.use()
  const shown = look.use()
  const words = useSettled(find.trim())
  const gone = Boolean(folder && foldersLoaded && !here)
  useEffect(() => {
    if (gone) void navigate({ to: "/files", replace: true })
  }, [gone, navigate])

  const looking = (words: string) => void navigate({ to: "/files", search: { folder, find: words || undefined }, replace: true })
  const add = (folder: boolean) => () => void pickFiles({ folder }).then((files) => upload(pickedFromInput(files)))
  const sending: PageAct = { key: "upload", label: "Upload", icon: Upload, color: "var(--ochre)", run: add(false) }
  const above = [undefined, ...path.slice(0, -1)].map((f) => ({
    key: f?.id ?? "top",
    title: f ? f.title || "Untitled" : "Files",
    to: "/files" as const,
    search: f ? { folder: f.id } : {},
    className: over === (f?.id ?? "top") ? "bg-ochre-soft ring-1 ring-ring" : undefined,
    ...dropTarget(f?.id ?? null, move, (on) => setOver(on ? (f?.id ?? "top") : undefined)),
  }))

  return (
    <div
      className="relative h-full"
      onDragOver={(e) => {
        if (!e.dataTransfer.types.includes("Files")) return
        e.preventDefault()
        setDragging(true)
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
      <Page scroller={scroller}>
        <PageHeader
          title={here ? <Crumbs above={above} title={here.title || "Untitled"} /> : "Files"}
          acts={[
            sending,
            { key: "folder", label: "New folder", icon: FolderPlus, color: "var(--ochre)", run: () => void newFolder(folder) },
            ...(canPickFolders ? [{ key: "tree", label: "Upload a folder", icon: FolderUp, color: "var(--ochre)", run: add(true) }] : []),
          ]}
          tools={here && <ThisFolder folder={here} all={folders} />}
        />
        <PageTools
          className="max-md:flex-wrap max-md:gap-x-1"
          right={
            <>
              <div className="relative w-52 max-lg:w-44 max-md:hidden">
                <Finding find={find} onFind={looking} />
              </div>
              {!words && <SortBy value={sort} onChange={order.set} options={sorts.map((value) => ({ value, label: sortNames[value] }))} />}
              <SegmentedControl
                aria-label="Show as"
                value={shown}
                onChange={look.set}
                options={[
                  { value: "list", label: <List aria-label="List" />, title: "List" },
                  { value: "grid", label: <LayoutGrid aria-label="Grid" />, title: "Grid" },
                ]}
              />
            </>
          }
        >
          {find !== "" && (
            <div className="relative w-full md:hidden">
              <Finding find={find} onFind={looking} />
            </div>
          )}
          <FilterChips value={kind} onChange={setKind} options={filters} />
        </PageTools>
        <Contents
          key={`${kind} ${words} ${folder} ${sort}`}
          asked={{ folder, kind, words, sort }}
          folders={folders}
          grid={shown === "grid"}
          upload={sending}
        />
      </Page>
      {dragging && (
        <div className="pointer-events-none absolute inset-3 flex items-center justify-center rounded-2xl border-2 border-dashed border-foreground/40 bg-background/85 font-serif text-[24px] font-medium">
          {here ? `Drop to put it in ${here.title}` : "Drop to upload"}
        </div>
      )}
    </div>
  )
}

function Finding({ find, onFind }: { find: string; onFind: (words: string) => void }) {
  const [words, setWords] = useTyped(find, onFind)
  return (
    <>
      <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
      <Input
        value={words}
        onChange={(e) => setWords(e.target.value)}
        onKeyDown={(e) => e.key === "Escape" && setWords("")}
        aria-label="Find by name or by the words inside"
        placeholder="Find in files"
        className="h-8 pr-8 pl-8 max-md:h-11"
      />
      {words && (
        <button
          aria-label="Clear"
          onClick={() => setWords("")}
          className="absolute top-1/2 right-1 flex size-6 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground hover:text-foreground max-md:size-10"
        >
          <X className="size-3.5" />
        </button>
      )}
    </>
  )
}

function ThisFolder({ folder, all }: { folder: FileFolderEntity; all: FileFolderEntity[] }) {
  const navigate = useNavigate()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          aria-label="More for this folder"
          title="More for this folder"
          className="size-8 max-md:size-11"
        >
          <MoreHorizontal className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <FolderMenu
          parts={dropdownParts}
          folder={folder}
          all={all}
          gone={() => void navigate({ to: "/files", search: folder.parent_id ? { folder: folder.parent_id } : {} })}
        />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

const captions = 48

function Contents({ asked, folders, grid, upload }: { asked: Asked; folders: FileFolderEntity[]; grid: boolean; upload: PageAct }) {
  const { folder, kind, words, sort } = asked
  const phone = useIsMobile()
  const browsing = !words && !kind
  const { total, at, show } = usePaged([...keys.files, "list", kind, words, sort, browsing ? (folder ?? "top") : "all"], (limit, offset) =>
    loadFiles(asked, limit, offset),
  )
  const { data: inside } = useFoldersIn(folder, browsing)
  const here = browsing
    ? folders
        .filter((f) => (f.parent_id ?? undefined) === folder)
        .sort((a, b) => a.title.localeCompare(b.title, undefined, { numeric: true }))
    : []

  if (total === undefined) return null
  const placeOf = (f: FileEntity) => folderPath(folders, f.parent_id).at(-1)?.title ?? ""
  return (
    <>
      {here.length > 0 && (
        <ul className={folderGrid}>
          {here.map((f) => (
            <li key={f.id} className="min-w-0">
              <FolderCell folder={f} all={folders} inside={inside?.get(f.id)} />
            </li>
          ))}
        </ul>
      )}
      {total === 0 ? (
        browsing ? (
          (folder ? here.length === 0 : here.every((f) => inside?.get(f.id)?.files === 0)) && (
            <Teach
              className={here.length > 0 ? "mt-8" : undefined}
              icon={Upload}
              title={folder ? "Nothing in this folder yet" : "No files yet"}
              act={upload}
            >
              Drop photos, PDFs and documents anywhere on this page. Arza reads the words in documents and pictures, so you can find a file
              by what it says.
            </Teach>
          )
        ) : (
          <p className="text-[15px] text-muted-foreground">
            {words ? `No file is called that, or says “${words}”.` : "No files of this kind."}
          </p>
        )
      ) : (
        <div className={here.length > 0 ? "mt-8" : ""}>
          <p role="status" className="mb-2 text-[13px] text-muted-foreground tabular-nums">
            {words && total === mostFound ? `The ${mostFound} best matches` : plural(total, "file")}
          </p>
          {grid ? (
            <Tiles
              sections={[{ key: "all", count: total }]}
              across={fitting(phone ? 140 : 168, 16)}
              gap={16}
              height={(width) => width + captions}
              keyOf={(i) => at(i)?.id ?? i}
              onRange={show}
            >
              {(i) => {
                const f = at(i)
                return f ? <FileTile file={f} all={folders} /> : <div className="aspect-square rounded-xl border bg-muted" />
              }}
            </Tiles>
          ) : (
            <Rows count={total} height={phone ? 60 : 48} keyOf={(i) => at(i)?.id ?? i} onRange={show}>
              {(i) => {
                const f = at(i)
                return f ? (
                  <FileRow file={f} all={folders} place={browsing ? undefined : placeOf(f)} />
                ) : (
                  <div className="flex h-12 items-center gap-3 max-md:h-15">
                    <span className="size-9 rounded-md bg-muted" />
                    <span className="h-3.5 w-48 rounded-md bg-muted" />
                  </div>
                )
              }}
            </Rows>
          )}
        </div>
      )}
    </>
  )
}
