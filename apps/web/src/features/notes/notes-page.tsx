import { Link, Outlet, useNavigate, useSearch } from "@tanstack/react-router"
import { FolderPlus, SquarePen } from "lucide-react"
import { useNoteFolders } from "@/api/hooks"
import type { FolderEntity } from "@/api/schema"
import { FolderFace, folderCell, folderGrid } from "@/components/folder-links"
import { Crumbs, Page, PageHeader } from "@/components/page"
import { useKeptScroll } from "@/lib/kept-scroll"
import { useIsMobile } from "@/lib/use-mobile"
import { byTitle, pathTo } from "./folders"
import { useNewNote } from "./new-note"
import { Blank, NoteCards, useNoteCards } from "./note-cards"
import { WithNoteMenu } from "./note-menu"
import { NotesPanel, NoteTree, useNewFolder } from "./note-tree"

export function NotesLayout() {
  const mobile = useIsMobile()
  if (mobile) return <Outlet />
  return (
    <div className="flex h-full print:block">
      <aside className="flex w-64 shrink-0 flex-col border-r print:hidden">
        <NotesPanel />
      </aside>
      <div className="h-full min-w-0 flex-1">
        <Outlet />
      </div>
    </div>
  )
}

export function NotesHome() {
  const phone = useIsMobile()
  const { folder, view } = useSearch({ from: "/app/notes/" })
  return <Notes key={`${folder} ${view}`} folder={folder} tree={phone && view === "folders" && !folder} />
}

const tabs = [
  ["recent", "Recent"],
  ["folders", "Folders"],
] as const

function Notes({ folder, tree }: { folder?: string; tree: boolean }) {
  const phone = useIsMobile()
  const navigate = useNavigate()
  const scroller = useKeptScroll()
  const newNote = useNewNote()
  const { data: folders = [], isSuccess } = useNoteFolders()
  const newFolder = useNewFolder()
  const path = pathTo(folders, folder)
  const here = path.at(-1)
  const acts = [
    { key: "note", label: "New note", icon: SquarePen, color: "var(--chart-3)", run: () => void newNote(folder), placed: true },
    { key: "folder", label: "New folder", icon: FolderPlus, color: "var(--chart-3)", run: () => newFolder(folder), placed: true },
  ]
  return (
    <Page scroller={scroller} className="max-w-6xl">
      {folder ? (
        <PageHeader
          level={phone ? 1 : 2}
          acts={acts}
          title={
            <Crumbs
              above={[
                { key: "notes", title: "Notes", to: "/notes", search: phone ? { view: "folders" } : {} },
                ...path
                  .slice(0, -1)
                  .map((f) => ({ key: f.id, title: f.title || "Untitled", to: "/notes" as const, search: { folder: f.id } })),
              ]}
              title={here ? here.title || "Untitled" : isSuccess ? "This folder is gone" : ""}
            />
          }
        />
      ) : (
        phone && (
          <PageHeader
            title="Notes"
            acts={acts}
            tabs={{
              value: tree ? "folders" : "recent",
              options: tabs,
              onChange: (tab) => void navigate({ to: "/notes", search: tab === "folders" ? { view: "folders" } : {}, replace: true }),
            }}
          />
        )
      )}
      {tree ? <NoteTree /> : <Recent folder={folder} here={here} folders={folders} />}
    </Page>
  )
}

function Recent({ folder, here, folders }: { folder?: string; here?: FolderEntity; folders: FolderEntity[] }) {
  const cards = useNoteCards(folder)
  const inside = folder ? folders.filter((f) => f.parent_id === folder).sort(byTitle) : []
  return (
    <>
      <Blank folder={here?.id} name={here?.title} />
      {inside.length > 0 && (
        <ul className={folderGrid + " mb-8"}>
          {inside.map((f) => (
            <li key={f.id} className="min-w-0">
              <WithNoteMenu item={f} folders={folders}>
                <Link to="/notes" search={{ folder: f.id }} className={folderCell}>
                  <FolderFace name={f.title || "Untitled"} locked={f.locked} color="var(--chart-3)" />
                </Link>
              </WithNoteMenu>
            </li>
          ))}
        </ul>
      )}
      {cards.total === 0 ? (
        <p className="font-serif text-[20px] leading-7 text-muted-foreground">
          {folder ? "Nothing written here yet." : "Plans, lists, meeting notes, journal pages. The first one starts above."}
        </p>
      ) : (
        <NoteCards folder={folder} cards={cards} />
      )}
    </>
  )
}
